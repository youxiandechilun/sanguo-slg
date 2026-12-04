package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

func TestRealAdvancedRecruitPityAndNotice(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	c, login, card := createDeliveryRole(t, base, 1001, "advroll")
	assets, ids := openDeliverySpecialAssets(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := assets.ApplyWithReason(ctx, card.Role, "delivery:advanced-tokens", "delivery.fixture",
		[]inventory.Delta{{Asset: "advanced_recruit_token", Amount: 200}}); err != nil {
		t.Fatal(err)
	}
	starting := c.balances(t)
	expected := recruit.Pity{}
	qualities, shards := make(map[string]int), make(map[string]int64)
	shardByGeneral := deliveryRecruitShardCatalog(t)
	var passedPurple, passedRed, duplicateCount int
	var last recruit.DrawReceipt
	for i := range 20 {
		command := recruit.DrawRequest{RequestID: fmt.Sprintf("advanced-natural-%d", i), HallID: recruit.AdvancedHall, DrawCount: 10, PaymentMethod: recruit.PayToken}
		draw := drawDeliveryAdvanced(t, c, command)
		if draw.Cost != (recruit.Cost{Asset: "advanced_recruit_token", Amount: 10}) || len(draw.Results) != 10 {
			t.Fatalf("batch %d is not a charged ten draw: %+v", i, draw)
		}
		for _, result := range draw.Results {
			if expected.Purple == 9 {
				passedPurple++
			}
			if expected.Red == 199 {
				passedRed++
			}
			expected = verifyDeliveryRecruitPity(t, expected, result.Quality)
			qualities[result.Quality]++
			if result.New && result.Shards != 0 || !result.New && result.Shards != 100 {
				t.Fatalf("wrong new/duplicate award: %+v", result)
			}
			if !result.New {
				asset := shardByGeneral[result.GeneralID]
				if asset == "" {
					t.Fatalf("no catalog shard for general %d", result.GeneralID)
				}
				shards[asset] += result.Shards
				duplicateCount++
			}
		}
		if draw.Pity != expected {
			t.Fatalf("batch %d persisted pity=%+v after sequential results, want %+v", i, draw.Pity, expected)
		}
		if i == 0 || i == 19 {
			if repeat := drawDeliveryAdvanced(t, c, command); !reflect.DeepEqual(draw, repeat) {
				t.Fatalf("same paid request returned a different receipt: %s", command.RequestID)
			}
		}
		last = draw
	}
	c.post("recruit.draw", recruit.DrawRequest{RequestID: "advanced-no-token", HallID: recruit.AdvancedHall, DrawCount: 1, PaymentMethod: recruit.PayToken}).
		decode(t, http.StatusConflict, 41006, nil)
	c = reloginTutorialRole(t, c, login, card)
	final := c.balances(t)
	if final["advanced_recruit_token"] != starting["advanced_recruit_token"]-200 || final["gold"] != starting["gold"] ||
		duplicateCount == 0 || readDeliveryAdvancedPity(t, c) != expected {
		t.Fatalf("advanced draws did not preserve cost, duplicate data or pity after relogin: expected pity=%+v, duplicates=%d", expected, duplicateCount)
	}
	for asset, count := range shards {
		if final[asset]-starting[asset] != count {
			t.Fatalf("duplicate shard %s balance delta=%d want=%d", asset, final[asset]-starting[asset], count)
		}
	}
	replayed := drawDeliveryAdvanced(t, c, recruit.DrawRequest{RequestID: last.RequestID, HallID: recruit.AdvancedHall, DrawCount: 10, PaymentMethod: recruit.PayToken})
	if !reflect.DeepEqual(last, replayed) {
		t.Fatal("advanced draw receipt did not recover after relogin")
	}
	t.Logf("natural 200 sequential paid draws: distribution=%v, reached purple-from-9=%d, red-from-199=%d, duplicate cards=%d at 100 exact shards; paid 20×10 tokens, no gold debit, terminal pity=%+v",
		qualities, passedPurple, passedRed, duplicateCount, expected)

	receiver, _, _ := createDeliveryRole(t, base, 1001, "notrecv")
	quiet, _, quietCard := createDeliveryRole(t, base, 1001, "notmute")
	crossRegion := openDeliveryRechargeFixtureRealm(t, ctx, db, clock.Now().Truncate(time.Second).Add(-time.Minute))
	remote, _, remoteCard := createDeliveryRole(t, base, crossRegion, "notfar")
	upstream, err := url.Parse(base.base)
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(upstream))
	t.Cleanup(edge.Close)
	var wss = websocket.Dialer{TLSClientConfig: edge.Client().Transport.(*http.Transport).TLSClientConfig.Clone(), HandshakeTimeout: 5 * time.Second}
	wssURL := "wss://" + edge.Listener.Addr().String() + "/api/game/v1/liveops.stream"
	wsURL := "ws://" + upstream.Host + "/api/game/v1/liveops.stream"
	_, rejected, err := wss.Dial(wssURL, nil)
	if err == nil || rejected == nil || rejected.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous WSS handshake did not return HTTP 401: %v", err)
	}
	if err := rejected.Body.Close(); err != nil {
		t.Fatal(err)
	}
	positive := connectDeliveryNotice(t, &wss, wssURL, receiver.token)
	muted := connectDeliveryNotice(t, websocket.DefaultDialer, wsURL+"?notices=0", quiet.token)
	foreign := connectDeliveryNotice(t, &wss, wssURL, remote.token)

	force := func(role model.Role, before recruit.Pity) {
		t.Helper()
		id, err := ids.Next()
		if err != nil {
			t.Fatal(err)
		}
		if err := recruit.NewMySQLRepo(db).SaveHall(ctx, role, recruit.AdvancedHall, recruit.HallState{ID: id, Pity: before}, true); err != nil {
			t.Fatal(err)
		}
		if err := assets.ApplyWithReason(ctx, role, "delivery:advanced-boundary-tokens", "delivery.fixture",
			[]inventory.Delta{{Asset: "advanced_recruit_token", Amount: 1}}); err != nil {
			t.Fatal(err)
		}
		t.Logf("fixture only: new role=%d origin=%d seeded advanced counters=%+v and 1 token", role.RoleID, role.OriginServerID, before)
	}
	purpleClient, _, purpleRole := createDeliveryRole(t, base, 1001, "advpurp")
	force(purpleRole.Role, recruit.Pity{Purple: 9, Red: 198})
	purple := drawDeliveryAdvanced(t, purpleClient, recruit.DrawRequest{RequestID: "purple-boundary", HallID: recruit.AdvancedHall, DrawCount: 1, PaymentMethod: recruit.PayToken})
	if purple.Pity != verifyDeliveryRecruitPity(t, recruit.Pity{Purple: 9, Red: 198}, purple.Results[0].Quality) {
		t.Fatalf("purple-boundary receipt contains wrong reset: %+v", purple)
	}
	t.Logf("controlled tenth purple boundary from (9,198) yielded %s with persisted %+v; underlying random roll is not published", purple.Results[0].Quality, purple.Pity)
	sender, senderLogin, senderCard := createDeliveryRole(t, base, 1001, "advred")
	force(senderCard.Role, recruit.Pity{Purple: 9, Red: 199})
	redRequest := recruit.DrawRequest{RequestID: "red-hard-boundary", HallID: recruit.AdvancedHall, DrawCount: 1, PaymentMethod: recruit.PayToken}
	firedAt := time.Now()
	red := drawDeliveryAdvanced(t, sender, redRequest)
	if len(red.Results) != 1 || red.Results[0].Quality != "red" || red.Pity != (recruit.Pity{}) {
		t.Fatalf("200th hard pity did not deliver a red and clear both counters: %+v", red)
	}
	tags := strconv.FormatInt(senderCard.Role.RoleID, 10)
	notice := waitDeliveryRecruitNotice(t, positive, tags)
	if notice.Channel != "system" || notice.SenderID != senderCard.Role.RoleID || notice.Notice.Entry != "advanced_recruit" ||
		notice.Notice.DisplaySeconds != 5 || notice.Nickname != senderCard.Nickname {
		t.Fatalf("unexpected recruit announcement metadata: %+v", notice)
	}
	t.Logf("controlled red hard boundary from (9,199): red general=%d, both counters zero; role=%d produced real system notice=%d over WSS after %v",
		red.Results[0].GeneralID, senderCard.Role.RoleID, notice.ID, time.Since(firedAt))
	if r := drawDeliveryAdvanced(t, sender, redRequest); !reflect.DeepEqual(red, r) {
		t.Fatal("red hard pity rerolled on replay")
	}
	sender = reloginTutorialRole(t, sender, senderLogin, senderCard)
	if readDeliveryAdvancedPity(t, sender) != (recruit.Pity{}) || sender.balances(t)["advanced_recruit_token"] != 0 {
		t.Fatal("hard pity reset or charge did not survive relogin")
	}
	muted.ping(t)
	foreign.ping(t)
	checkNoDeliveryRecruitNotice(t, tags, muted, foreign)
	sender.post("liveops.chat", liveops.ChatCommand{Action: "invite", RequestID: "recruit-notice-filter-invite", PeerID: quietCard.Role.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	quiet.post("liveops.chat", liveops.ChatCommand{Action: "accept", RequestID: "recruit-notice-filter-accept", PeerID: senderCard.Role.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	var whisper liveops.ChatResult
	sender.post("liveops.chat", liveops.ChatCommand{Action: "send", RequestID: "recruit-notice-filter-control", PeerID: quietCard.Role.RoleID,
		Channel: "whisper", Text: "招募公告订阅对照"}).decode(t, http.StatusOK, 0, &whisper)
	if whisper.Message == nil {
		t.Fatal("ordinary chat did not publish its positive control")
	}
	waitDeliveryOrdinaryMessage(t, muted, whisper.Message.ID)
	t.Logf("negative subscriptions stayed connected: same-zone native WS with notices=0 and original region %d WSS observed no matching red-recruit notice",
		remoteCard.Role.OriginServerID)
	t.Logf("same notices=0 connection still received the authorized ordinary whisper HTTP→WS: %d", whisper.Message.ID)
	var sources, persisted, published int
	err = db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM game_notice_sources WHERE server_id=? AND origin_server_id=? AND role_id=?),
		(SELECT COUNT(*) FROM game_chat_messages WHERE server_id=? AND role_id=? AND channel='system'),
		(SELECT COUNT(*) FROM game_chat_outbox WHERE server_id=? AND published=TRUE
		 AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.message.message_id'))=?)`,
		senderCard.Role.ServerID, senderCard.Role.OriginServerID, senderCard.Role.RoleID,
		senderCard.Role.ServerID, senderCard.Role.RoleID, senderCard.Role.ServerID, strconv.FormatInt(notice.ID, 10)).
		Scan(&sources, &persisted, &published)
	if err != nil || sources != 1 || persisted != 1 || published != 1 {
		t.Fatalf("red result notice and reliable replay did not persist exactly once: sources=%d messages=%d published=%d error=%v", sources, persisted, published, err)
	}
	t.Log("MySQL one durable notice source, one system message, one published Redis outbox item; red draw retry gave no second notice")
}

func verifyDeliveryRecruitPity(t *testing.T, prior recruit.Pity, quality string) recruit.Pity {
	t.Helper()
	if quality != "green" && quality != "blue" && quality != "purple" && quality != "red" ||
		prior.Purple == 9 && quality != "purple" && quality != "red" || prior.Red == 199 && quality != "red" {
		t.Fatalf("advanced draw returned %s with prior pity %+v", quality, prior)
	}
	prior.Purple++
	prior.Red++
	if quality == "purple" || quality == "red" {
		prior.Purple = 0
	}
	if quality == "red" {
		prior.Red = 0
	}
	return prior
}

func deliveryRecruitShardCatalog(t *testing.T) map[int]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "configs", "items.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Items []struct {
			ID      string `json:"item_id"`
			Kind    string `json:"kind"`
			General int    `json:"general_id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	result := make(map[int]string)
	for _, item := range catalog.Items {
		if item.Kind == "general_shard" {
			result[item.General] = item.ID
		}
	}
	return result
}

func drawDeliveryAdvanced(t *testing.T, c deliveryRequestClient, command recruit.DrawRequest) recruit.DrawReceipt {
	t.Helper()
	var result recruit.DrawReceipt
	c.post("recruit.draw", command).decode(t, http.StatusOK, 0, &result)
	return result
}

func readDeliveryAdvancedPity(t *testing.T, c deliveryRequestClient) recruit.Pity {
	t.Helper()
	var result recruit.RecruitStatus
	c.post("recruit.status", struct{}{}).decode(t, http.StatusOK, 0, &result)
	for _, hall := range result.Halls {
		if hall.HallID == recruit.AdvancedHall {
			return hall.Pity
		}
	}
	t.Fatal("advanced hall is missing from recruit.status")
	return recruit.Pity{}
}

type deliveryNoticeSocket struct {
	conn   *websocket.Conn
	pongs  chan string
	frames chan liveops.ChatMessage
	done   chan error
}

func connectDeliveryNotice(t *testing.T, dialer *websocket.Dialer, endpoint, token string) deliveryNoticeSocket {
	t.Helper()
	conn, response, err := dialer.Dial(endpoint, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil || response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("notice stream handshake at %s failed: %v", endpoint, err)
	}
	stream := deliveryNoticeSocket{conn: conn, pongs: make(chan string, 2), frames: make(chan liveops.ChatMessage, 20), done: make(chan error, 1)}
	conn.SetPongHandler(func(payload string) error {
		stream.pongs <- payload
		return nil
	})
	stopping := make(chan struct{})
	t.Cleanup(func() {
		close(stopping)
		_ = conn.Close()
	})
	go func() {
		for {
			var message liveops.ChatMessage
			if err := conn.ReadJSON(&message); err != nil {
				stream.done <- err
				return
			}
			select {
			case stream.frames <- message:
			case <-stopping:
				return
			}
		}
	}()
	stream.ping(t)
	return stream
}

func (s deliveryNoticeSocket) ping(t *testing.T) {
	t.Helper()
	key := strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := s.conn.WriteControl(websocket.PingMessage, []byte(key), time.Now().Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case value := <-s.pongs:
		if value != key {
			t.Fatalf("notice subscriber reported an unexpected ping token %q", value)
		}
	case err := <-s.done:
		t.Fatalf("notice stream stopped before ping proof: %v", err)
	case <-time.After(4 * time.Second):
		t.Fatal("notice stream did not answer ping")
	}
}

func waitDeliveryRecruitNotice(t *testing.T, s deliveryNoticeSocket, subject string) liveops.ChatMessage {
	t.Helper()
	deadline := time.After(14 * time.Second)
	for {
		select {
		case got := <-s.frames:
			if matchesDeliveryRecruitNotice(got, subject) {
				return got
			}
		case err := <-s.done:
			t.Fatalf("same-zone notice stream stopped: %v", err)
		case <-deadline:
			t.Fatal("true recruit notice did not reach authorized same-zone WSS")
		}
	}
}

func checkNoDeliveryRecruitNotice(t *testing.T, subject string, quiet, foreign deliveryNoticeSocket) {
	t.Helper()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case got := <-quiet.frames:
			if matchesDeliveryRecruitNotice(got, subject) {
				t.Fatalf("notice arrived in same-zone notices=0 stream: %d", got.ID)
			}
		case got := <-foreign.frames:
			if matchesDeliveryRecruitNotice(got, subject) {
				t.Fatalf("notice leaked to another logical realm: %d", got.ID)
			}
		case err := <-quiet.done:
			t.Fatalf("quiet stream disconnected while observing filter: %v", err)
		case err := <-foreign.done:
			t.Fatalf("foreign stream disconnected while observing filter: %v", err)
		case <-timer.C:
			return
		}
	}
}

func matchesDeliveryRecruitNotice(message liveops.ChatMessage, subject string) bool {
	return message.Notice != nil && message.Notice.Kind == "recruit_red" && message.Notice.Subject == subject
}

func waitDeliveryOrdinaryMessage(t *testing.T, s deliveryNoticeSocket, id int64) {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case got := <-s.frames:
			if got.ID == id && got.Channel == "whisper" && got.Notice == nil {
				return
			}
		case err := <-s.done:
			t.Fatalf("muted-notices stream could not receive the ordinary message: %v", err)
		case <-deadline:
			t.Fatal("muted-notices stream did not receive the ordinary message")
		}
	}
}
