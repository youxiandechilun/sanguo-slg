package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

func openDeliveryOperations(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_OPERATIONS_", "http://127.0.0.1:18096", "sanguo_delivery_operations_test")
	if _, err := db.Exec(`UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))
		WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at)
		VALUES(902,'运营发奖隔离对照',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 2 DAY))`); err != nil {
		t.Fatal(err)
	}
	return base, db
}

const (
	opsPreview = "/api/ops/v1/batches.preview"
	opsCommit  = "/api/ops/v1/batches.commit"
	opsReceipt = "/api/ops/v1/batches.receipt"
)

func TestRealPrivateGameOperationsAnnouncementAndAwards(t *testing.T) {
	base, db := openDeliveryOperations(t)
	key := os.Getenv("SANGUO_TEST_OPERATIONS_KEY")
	if len(key) < 32 {
		t.Fatal("set the isolated operations credential without disclosing its value")
	}
	ops := deliveryRequestClient{base: "http://127.0.0.1:28096", client: base.client, token: key}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	a, login, aCard := createDeliveryRole(t, base, 1001, "opswin")
	b, _, bCard := createDeliveryRole(t, base, 1001, "opspeer")
	foreign, _, foreignCard := createDeliveryRole(t, base, 902, "opsiso")
	batchID := "ops-" + strconv.FormatInt(aCard.RoleID, 36)
	batch := operations.Batch{
		BatchID: batchID, ServerID: 1001, Scope: "roles",
		Recipients:   []operations.Recipient{{OriginServerID: aCard.OriginServerID, RoleID: aCard.RoleID}},
		Subject:      "隔离服运营发奖 " + batchID,
		Grants:       []inventory.Delta{{Asset: "gold", Amount: 7}, {Asset: "expbook", Amount: 11}, {Asset: "general_3401", Amount: 1}},
		Announcement: "隔离服运营公告 " + batchID,
	}
	if exposed := base.do(http.MethodPost, opsPreview, batch); exposed.status != http.StatusNotFound {
		t.Fatalf("operations were exposed on the public game listener: HTTP %d", exposed.status)
	}
	gameToken := ops
	gameToken.token = a.token
	gameToken.do(http.MethodPost, opsPreview, batch).decode(t, http.StatusUnauthorized, 40199, nil)
	guest := ops
	guest.token = ""
	guest.do(http.MethodPost, opsPreview, batch).decode(t, http.StatusUnauthorized, 40199, nil)
	badTarget := batch
	badTarget.Recipients = []operations.Recipient{{OriginServerID: foreignCard.OriginServerID, RoleID: foreignCard.RoleID}}
	ops.do(http.MethodPost, opsPreview, badTarget).decode(t, http.StatusConflict, 40997, nil)
	badAsset := batch
	badAsset.Grants = []inventory.Delta{{Asset: "made_up_asset", Amount: 1}}
	ops.do(http.MethodPost, opsPreview, badAsset).decode(t, http.StatusBadRequest, 40099, nil)

	var planned operations.Preview
	ops.do(http.MethodPost, opsPreview, batch).decode(t, http.StatusOK, 0, &planned)
	if len(planned.PreviewHash) != 64 || planned.RecipientCount != 1 || !slices.Equal(planned.Recipients, batch.Recipients) {
		t.Fatalf("targeted preview differs from the selected original role: %+v", planned)
	}
	aBefore, bBefore, otherBefore := a.balances(t), b.balances(t), foreign.balances(t)
	checkOpsNoMail(t, a, batch.Subject)
	if records := countOperationAudit(t, db, 1001, batchID); records != 0 {
		t.Fatal("preview unexpectedly created an audit-write receipt")
	}

	upstream, err := url.Parse(base.base)
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(upstream))
	t.Cleanup(edge.Close)
	transport := edge.Client().Transport.(*http.Transport)
	dialer := websocket.Dialer{TLSClientConfig: transport.TLSClientConfig.Clone(), HandshakeTimeout: 5 * time.Second}
	ws := "wss://" + edge.Listener.Addr().String() + "/api/game/v1/liveops.stream"
	aWS := connectDeliveryNotice(t, &dialer, ws, a.token)
	bWS := connectDeliveryNotice(t, &dialer, ws, b.token)
	otherWS := connectDeliveryNotice(t, &dialer, ws, foreign.token)
	aWS.ping(t)
	bWS.ping(t)
	otherWS.ping(t)

	redisClient := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16419"})
	defer redisClient.Close()
	topic1001, topic902 := "sg:1001:game:chat", "sg:902:game:chat"
	sub := redisClient.Subscribe(ctx, topic1001, topic902)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	incoming := sub.Channel()
	started := time.Now()
	command := operations.Commit{Batch: batch, PreviewHash: planned.PreviewHash}
	responses := make(chan deliveryResponse, 2)
	trigger := make(chan struct{})
	for range 2 {
		go func() {
			<-trigger
			responses <- ops.do(http.MethodPost, opsCommit, command)
		}()
	}
	close(trigger)
	var committed, retry operations.Receipt
	(<-responses).decode(t, http.StatusOK, 0, &committed)
	(<-responses).decode(t, http.StatusOK, 0, &retry)
	if !reflect.DeepEqual(committed, retry) || committed.MailCount != 1 || committed.NoticeID <= 0 ||
		committed.Operator != "专项运维验收" || committed.DeliveryKey == "" || !reflect.DeepEqual(committed.Preview, planned) {
		t.Fatalf("parallel targeted commit did not return one receipt: %+v %+v", committed, retry)
	}
	waitOperationNotice(t, aWS, committed.NoticeID, batchID, batch.Announcement, "mail")
	waitOperationNotice(t, bWS, committed.NoticeID, batchID, batch.Announcement, "mail")
	redisFrame := waitOperationRedis(t, incoming, committed.NoticeID)
	if redisFrame.Channel != topic1001 {
		t.Fatalf("operation notice was published to Redis channel %s", redisFrame.Channel)
	}
	actualDelay := time.Since(started)
	otherWS.ping(t)
	assertNoOtherOpsDelivery(t, incoming, aWS, bWS, otherWS, committed.NoticeID)

	previous := command
	previous.Grants = []inventory.Delta{{Asset: "gold", Amount: 8}}
	ops.do(http.MethodPost, opsCommit, previous).decode(t, http.StatusConflict, 40999, nil)
	a = reloginTutorialRole(t, a, login, aCard)
	var afterLogin operations.Receipt
	ops.do(http.MethodPost, opsReceipt, map[string]any{"server_id": 1001, "batch_id": batchID}).
		decode(t, http.StatusOK, 0, &afterLogin)
	if !reflect.DeepEqual(afterLogin, committed) || countOperationAudit(t, db, 1001, batchID) != 1 {
		t.Fatal("operator identity, recipient snapshot or original audit receipt was lost")
	}
	var history liveops.ChatResult
	b.post("liveops.chat", liveops.ChatCommand{Action: "history", Channel: "system"}).decode(t, http.StatusOK, 0, &history)
	if !slices.ContainsFunc(history.Messages, func(item liveops.ChatMessage) bool { return item.ID == committed.NoticeID }) {
		t.Fatal("system history did not retain the Redis-delivered notice")
	}
	history = liveops.ChatResult{}
	foreign.post("liveops.chat", liveops.ChatCommand{Action: "history", Channel: "system"}).decode(t, http.StatusOK, 0, &history)
	if slices.ContainsFunc(history.Messages, func(item liveops.ChatMessage) bool { return item.ID == committed.NoticeID }) {
		t.Fatal("system history leaked to another logical realm")
	}
	if !reflect.DeepEqual(aBefore, a.balances(t)) {
		t.Fatal("unclaimed stack items unexpectedly changed before mail claim")
	}
	var owned []formation.OwnedGeneral
	a.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	if len(owned) != 1 || owned[0].GeneralID != 3401 {
		t.Fatalf("the whole general did not enter the official roster: %+v", owned)
	}
	rewards := []inventory.Delta{{Asset: "expbook", Amount: 11}, {Asset: "gold", Amount: 7}}
	claimDeliveryImperialMail(t, a, batch.Subject, mail.CategorySystem, rewards)
	checkOpsNoMail(t, b, batch.Subject)
	checkOpsNoMail(t, foreign, batch.Subject)
	if !reflect.DeepEqual(bBefore, b.balances(t)) || !reflect.DeepEqual(otherBefore, foreign.balances(t)) {
		t.Fatal("non-recipients received assets from the targeted operation")
	}
	assertOperationPersisted(t, db, committed, aCard.Role, 2)
	t.Logf("targeted batch=%s auth=401/404, typed preview=1, two simultaneous commits shared one receipt; actual general and two mail assets reached only role %d; Redis=%s and two same-zone WSS receivers, zero cross-zone frames, commit-to-proofs=%s",
		batchID, aCard.RoleID, topic1001, actualDelay)

	zone := operations.Batch{BatchID: batchID + "-realm", ServerID: 1001, Scope: "server", Subject: "按区奖励 " + batchID,
		Grants: []inventory.Delta{{Asset: "copper", Amount: 13}}}
	var beforeChange operations.Preview
	ops.do(http.MethodPost, opsPreview, zone).decode(t, http.StatusOK, 0, &beforeChange)
	if !slices.Contains(beforeChange.Recipients, operations.Recipient{OriginServerID: bCard.OriginServerID, RoleID: bCard.RoleID}) {
		t.Fatal("realm preview missed an existing character from the target realm")
	}
	newPlayer, _, newest := createDeliveryRole(t, base, 1001, "opsnew")
	ops.do(http.MethodPost, opsCommit, operations.Commit{Batch: zone, PreviewHash: beforeChange.PreviewHash}).
		decode(t, http.StatusConflict, 40999, nil)
	if countOperationAudit(t, db, 1001, zone.BatchID) != 0 {
		t.Fatal("rejected stale preview created a batch record")
	}
	var changedPreview operations.Preview
	ops.do(http.MethodPost, opsPreview, zone).decode(t, http.StatusOK, 0, &changedPreview)
	if changedPreview.RecipientCount != beforeChange.RecipientCount+1 || changedPreview.PreviewHash == beforeChange.PreviewHash ||
		!slices.Contains(changedPreview.Recipients, operations.Recipient{OriginServerID: newest.OriginServerID, RoleID: newest.RoleID}) {
		t.Fatal("realm preview failed to include the newly created role")
	}
	var zoneReceipt operations.Receipt
	ops.do(http.MethodPost, opsCommit, operations.Commit{Batch: zone, PreviewHash: changedPreview.PreviewHash}).
		decode(t, http.StatusOK, 0, &zoneReceipt)
	if zoneReceipt.MailCount != changedPreview.RecipientCount || zoneReceipt.NoticeID != 0 || zoneReceipt.DeliveryKey == "" {
		t.Fatalf("zone receipt did not enumerate the exact snapshot: %+v", zoneReceipt)
	}
	claimDeliveryImperialMail(t, a, zone.Subject, mail.CategorySystem, zone.Grants)
	claimDeliveryImperialMail(t, b, zone.Subject, mail.CategorySystem, zone.Grants)
	claimDeliveryImperialMail(t, newPlayer, zone.Subject, mail.CategorySystem, zone.Grants)
	checkOpsNoMail(t, foreign, zone.Subject)
	var mailed int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_mail WHERE server_id=1001 AND request_id=?`, zoneReceipt.DeliveryKey).Scan(&mailed); err != nil ||
		mailed != zoneReceipt.MailCount {
		t.Fatalf("mail count %d did not match zone receipt %d: %v", mailed, zoneReceipt.MailCount, err)
	}
	t.Logf("realm batch %s rejected stale membership, re-preview captured %d recipients, one batch receipt and %d mails; three separate official claims and foreign exclusion verified",
		zone.BatchID, zoneReceipt.RecipientCount, mailed)
	announcement := operations.Batch{BatchID: batchID + "-announcement", ServerID: 902, Announcement: "单区独立运营公告 " + batchID}
	var announcePlan operations.Preview
	ops.do(http.MethodPost, opsPreview, announcement).decode(t, http.StatusOK, 0, &announcePlan)
	if announcePlan.RecipientCount != 0 || len(announcePlan.Recipients) != 0 {
		t.Fatal("announcement-only preview included reward recipients")
	}
	var announceReceipt operations.Receipt
	ops.do(http.MethodPost, opsCommit, operations.Commit{Batch: announcement, PreviewHash: announcePlan.PreviewHash}).
		decode(t, http.StatusOK, 0, &announceReceipt)
	if announceReceipt.MailCount != 0 || announceReceipt.NoticeID <= 0 || announceReceipt.DeliveryKey != "" {
		t.Fatalf("announcement-only job produced reward mail or lacked a notice: %+v", announceReceipt)
	}
	waitOperationNotice(t, otherWS, announceReceipt.NoticeID, announcement.BatchID, announcement.Announcement, "system")
	if packet := waitOperationRedis(t, incoming, announceReceipt.NoticeID); packet.Channel != topic902 {
		t.Fatalf("announcement-only job published to unexpected topic %s", packet.Channel)
	}
	assertNoOtherOpsDelivery(t, incoming, otherWS, aWS, bWS, announceReceipt.NoticeID)
	t.Log("announcement-only job wrote one notice for the 902 topic and WSS with zero reward recipients or mails; 1001 peers received no frame")
}

func waitOperationNotice(t *testing.T, stream deliveryNoticeSocket, id int64, batch, text, entry string) {
	t.Helper()
	timeout := time.NewTimer(8 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case message := <-stream.frames:
			if message.ID != id {
				continue
			}
			if message.Channel != "system" || message.SenderID != 0 || message.Notice == nil || message.Notice.Kind != "operations_announcement" ||
				message.Notice.Entry != entry || message.Notice.Subject != batch || message.Text != text {
				t.Fatalf("operations WSS envelope did not match the committed job: %+v", message)
			}
			return
		case err := <-stream.done:
			t.Fatalf("WSS disconnected before receiving operations notice: %v", err)
		case <-timeout.C:
			t.Fatal("did not receive operations notice over WSS")
		}
	}
}

func waitOperationRedis(t *testing.T, in <-chan *redis.Message, id int64) *redis.Message {
	t.Helper()
	timeout := time.NewTimer(6 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case packet, ok := <-in:
			if !ok {
				t.Fatal("Redis operations observer disconnected")
			}
			var frame struct{ Message liveops.ChatMessage }
			if err := json.Unmarshal([]byte(packet.Payload), &frame); err == nil && frame.Message.ID == id {
				return packet
			}
		case <-timeout.C:
			t.Fatal("no Redis Pub/Sub frame matched the operation receipt")
		}
	}
}

func assertNoOtherOpsDelivery(t *testing.T, in <-chan *redis.Message, a, b, foreign deliveryNoticeSocket, id int64) {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case packet := <-in:
			var frame struct{ Message liveops.ChatMessage }
			if json.Unmarshal([]byte(packet.Payload), &frame) == nil && frame.Message.ID == id {
				t.Fatalf("duplicate Pub/Sub or foreign Redis notice appeared on %s", packet.Channel)
			}
		case item := <-a.frames:
			if item.ID == id {
				t.Fatal("commit replay repeated the first subscriber's notice")
			}
		case item := <-b.frames:
			if item.ID == id {
				t.Fatal("commit replay repeated the same-zone peer's notice")
			}
		case item := <-foreign.frames:
			if item.ID == id {
				t.Fatal("committed notice leaked to foreign WSS")
			}
		case err := <-foreign.done:
			t.Fatalf("foreign WSS transport became unavailable: %v", err)
		case <-timer.C:
			return
		}
	}
}

func checkOpsNoMail(t *testing.T, c deliveryRequestClient, subject string) {
	t.Helper()
	var page mail.Page
	c.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &page)
	if slices.ContainsFunc(page.Letters, func(letter mail.Letter) bool { return letter.Subject == subject }) {
		t.Fatalf("unexpected operations mail %s was visible", subject)
	}
}

func countOperationAudit(t *testing.T, db *sql.DB, server int64, batchID string) int {
	t.Helper()
	var total int
	err := db.QueryRow(`SELECT COUNT(*) FROM game_operation_batches WHERE server_id=? AND batch_id=?`, server, batchID).Scan(&total)
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func assertOperationPersisted(t *testing.T, db *sql.DB, receipt operations.Receipt, role model.Role, assets int) {
	t.Helper()
	var notices, published, ledger, mailRows int
	const sql = `SELECT
		(SELECT COUNT(*) FROM game_chat_messages WHERE server_id=? AND id=? AND channel='system'),
		(SELECT COUNT(*) FROM game_chat_outbox WHERE server_id=? AND published=TRUE AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.message.message_id'))=?),
		(SELECT COUNT(*) FROM currency_ledger l JOIN game_mail m ON l.request_id=CONCAT('mail:',m.id)
			WHERE l.server_id=? AND l.origin_server_id=? AND l.player_id=? AND l.reason='mail.claim'
			AND m.origin_server_id=l.origin_server_id AND m.role_id=l.player_id AND m.request_id=?),
		(SELECT COUNT(*) FROM game_mail WHERE origin_server_id=? AND role_id=? AND request_id=? AND claimed_at IS NOT NULL)`
	err := db.QueryRow(sql, role.ServerID, receipt.NoticeID, role.ServerID, strconv.FormatInt(receipt.NoticeID, 10),
		role.ServerID, role.OriginServerID, role.RoleID, receipt.DeliveryKey, role.OriginServerID, role.RoleID, receipt.DeliveryKey).
		Scan(&notices, &published, &ledger, &mailRows)
	if err != nil || notices != 1 || published != 1 || ledger != assets || mailRows != 1 {
		t.Fatalf("durable notice=%d published=%d ledger=%d claimed mail=%d: %v", notices, published, ledger, mailRows, err)
	}
}

type operationsAnnouncementFault struct {
	*liveops.ChatService
	failure error
}

func (a *operationsAnnouncementFault) PublishOperationNotice(ctx context.Context, server int64, batchID, text string, hasMail bool) (int64, error) {
	id, err := a.ChatService.PublishOperationNotice(ctx, server, batchID, text, hasMail)
	if err == nil && a.failure != nil {
		err = a.failure
		a.failure = nil
	}
	return id, err
}

func TestRealGameOperationsRollbackAfterOutbox(t *testing.T) {
	base, db := openDeliveryOperations(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	player, _, card := createDeliveryRole(t, base, 1001, "opsback")
	deps := newDeliverySeasonDependencies(t, db)
	chatRules, err := liveops.LoadChatRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	rosterRules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	roster := recruit.NewService(rosterRules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	chat := liveops.NewChatService(chatRules, liveops.NewChatMySQLRepo(db, deps.ids), deps.accounts, nil, deps.ids, clock.Now, nil)
	cause := errors.New("isolated failure after transaction enqueued operations outbox")
	injected := &operationsAnnouncementFault{ChatService: chat, failure: cause}
	service := operations.NewService(db, account.NewMySQLRepo(db), deps.mailbox, roster, injected, deps.assets.CanMoveAsset,
		func(id int) bool { return id == 3401 }, clock.Now)
	batch := operations.Batch{
		BatchID: "ops-back-" + strconv.FormatInt(card.RoleID, 36), ServerID: 1001, Scope: "roles",
		Recipients: []operations.Recipient{{OriginServerID: card.OriginServerID, RoleID: card.RoleID}},
		Grants:     []inventory.Delta{{Asset: "gold", Amount: 3}, {Asset: "general_3401", Amount: 1}},
	}
	batch.Subject, batch.Announcement = batch.BatchID, "原子回退验收 "+batch.BatchID
	plan, err := service.Preview(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	cmd := operations.Commit{Batch: batch, PreviewHash: plan.PreviewHash}
	failed, err := service.Commit(ctx, cmd, "事务验证")
	if !errors.Is(err, cause) || failed.NoticeID <= 0 || injected.failure != nil {
		t.Fatalf("expected the fault after actual system notice and outbox writes: %v", err)
	}
	if n := countOperationAudit(t, db, 1001, batch.BatchID); n != 0 {
		t.Fatal("failed transaction committed its audit reservation")
	}
	var notices, queued int
	err = db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM game_chat_messages WHERE server_id=1001 AND JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.notice.subject'))=?),
		(SELECT COUNT(*) FROM game_chat_outbox WHERE server_id=1001 AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.message.notice.subject'))=?)`,
		batch.BatchID, batch.BatchID).Scan(&notices, &queued)
	if err != nil || notices != 0 || queued != 0 {
		t.Fatalf("failed transaction leaked system message or outbox: %d/%d %v", notices, queued, err)
	}
	checkOpsNoMail(t, player, batch.Subject)
	var owned []formation.OwnedGeneral
	player.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	if len(owned) != 0 {
		t.Fatal("failed operation left its general in the roster")
	}
	retry, err := service.Commit(ctx, cmd, "事务验证")
	if err != nil || retry.MailCount != 1 || retry.NoticeID == 0 {
		t.Fatalf("same batch failed to recover after rollback: %+v %v", retry, err)
	}
	claimDeliveryImperialMail(t, player, batch.Subject, mail.CategorySystem, []inventory.Delta{{Asset: "gold", Amount: 3}})
	t.Log("forced failure after the actual system notice/outbox writes rolled back batch, notice, mail and whole general; exact retry committed one mail, one notice and one audit row")
}

func TestPrivateOperationsDisabledAndLoopbackOnly(t *testing.T) {
	t.Setenv("GAME_OPERATIONS_ADDR", "")
	t.Setenv("GAME_OPERATIONS_KEY", "")
	t.Setenv("GAME_OPERATIONS_OPERATOR", "")
	if listener, err := startPrivateOperations(nil, nil, ""); err != nil || listener != nil {
		t.Fatalf("an omitted operations configuration must leave the listener disabled: %v", err)
	}
	t.Setenv("GAME_OPERATIONS_ADDR", "0.0.0.0:28096")
	if listener, err := startPrivateOperations(nil, nil, ""); err == nil || listener != nil {
		t.Fatal("a non-loopback operations listener was accepted")
	}
}
