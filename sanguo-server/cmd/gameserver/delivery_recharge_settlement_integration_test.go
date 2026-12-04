package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

func TestRealBatch5OpeningRechargeSettlement(t *testing.T) {
	base, db := openDeliveryBatchRealm(t, 5)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	opened := clock.Now()
	realm := openDeliveryRechargeFixtureRealm(t, ctx, db, opened)
	a, login, aCard := createDeliveryRole(t, base, realm, "ranktop")
	b, _, bCard := createDeliveryRole(t, base, realm, "ranklow")
	if aCard.Role.ServerID != realm || bCard.Role.OriginServerID != realm {
		t.Fatal("the recharge settlement participants did not enter the isolated fixture realm")
	}
	var refundCandidate liveops.PaymentNotice
	for i := 0; i < 7; i++ {
		n := newDeliveryPaymentNotice(aCard.Role, fmt.Sprintf("rank-648-%d", i), "jade_648", 64800)
		sendDeliveryPaymentNotice(t, base, n).decode(t, http.StatusOK, 0, nil)
		if i < 5 {
			refundCandidate = newDeliveryPaymentNotice(bCard.Role, fmt.Sprintf("rank-648-%d", i), "jade_648", 64800)
			sendDeliveryPaymentNotice(t, base, refundCandidate).decode(t, http.StatusOK, 0, nil)
		}
	}
	verifyDeliveryRechargeScore(t, a, aCard.Role, 45360)
	verifyDeliveryRechargeScore(t, b, bCard.Role, 32400)

	deps := newDeliverySeasonDependencies(t, db)
	commerceRules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruitRules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	roster := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	at := &deliverySeasonClock{}
	commercial := liveops.NewCommercial(commerceRules, liveops.NewCommercialRepo(db, deps.ids), deps.accounts, deps.assets, roster,
		deps.mailbox, []byte(strings.Repeat("b", 32)), at.now)
	wireOpeningRankTitles(commercial, db, deps.teams)
	harness := deps.handler(t, commercial)
	fixture := deliveryRequestClient{base: harness.URL, client: base.client}
	start := clock.DayStart(opened)
	end := start.AddDate(0, 0, 7)
	ready := end.Add(24 * time.Hour)
	settlementKey := "open_server_recharge_rank:" + start.Format("20060102")
	at.set(end.Add(time.Hour))
	if err := commercial.Tick(ctx, realm, at.now()); err != nil {
		t.Fatal(err)
	}
	assertDeliveryRechargeNotSettled(t, ctx, db, realm, settlementKey)
	t.Logf("recharge realm %d paid scores before confirmation 45360/32400; ranking end %s, payout deadline %s, no frozen reward one hour after end",
		realm, end.Format(time.RFC3339), ready.Format(time.RFC3339))
	late := newDeliveryPaymentNotice(aCard.Role, "rank-late-in-window", "jade_648", 64800)
	late.PaidAt, late.IssuedAt = end.Add(-time.Minute), at.now()
	sendDeliveryPaymentNotice(t, fixture, late).decode(t, http.StatusOK, 0, nil)
	sendDeliveryPaymentNotice(t, fixture, late).decode(t, http.StatusOK, 0, nil)
	refund := refundCandidate
	refund.Event, refund.IssuedAt = "refunded", at.now()
	refund.RefundAt = &refund.IssuedAt
	sendDeliveryPaymentNotice(t, fixture, refund).decode(t, http.StatusOK, 0, nil)
	sendDeliveryPaymentNotice(t, fixture, refund).decode(t, http.StatusOK, 0, nil)
	aRead := a
	aRead.base = harness.URL
	bRead := b
	bRead.base = harness.URL
	verifyDeliveryRechargeScore(t, aRead, aCard.Role, 51840)
	verifyDeliveryRechargeScore(t, bRead, bCard.Role, 25920)
	at.set(ready.Add(-time.Second))
	if err := commercial.Tick(ctx, realm, at.now()); err != nil {
		t.Fatal(err)
	}
	assertDeliveryRechargeNotSettled(t, ctx, db, realm, settlementKey)
	t.Log("before 24h grace closes: one confirmed late paid order raised first to 51840; duplicate refund cut second to 25920, below 30000 rank-2 minimum")
	at.set(ready)
	for range 2 {
		if err := commercial.Tick(ctx, realm, at.now()); err != nil {
			t.Fatal(err)
		}
	}
	const mailSubject = "充值风云榜结算奖励"
	claimDeliveryImperialMail(t, a, mailSubject, mail.CategoryRankReward, []inventory.Delta{
		{Asset: "exclusive_weapon_6401", Amount: 1}, {Asset: "launch_gold_choice", Amount: 1}, {Asset: "launch_emperor", Amount: 1},
	})
	var generals []formation.OwnedGeneral
	a = reloginTutorialRole(t, a, login, aCard)
	aRead.token = a.token
	a.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &generals)
	if !slices.ContainsFunc(generals, func(row formation.OwnedGeneral) bool { return row.GeneralID == 6401 }) {
		t.Fatal("opening rank champion's trusted whole-general grant did not reach roster")
	}
	var inbox mail.Page
	b.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	if slices.ContainsFunc(inbox.Letters, func(letter mail.Letter) bool { return letter.Subject == mailSubject }) {
		t.Fatal("opening second place below the threshold received a ranked award")
	}
	var settled bool
	var frozen string
	err = db.QueryRowContext(ctx, `SELECT settled,JSON_UNQUOTE(JSON_EXTRACT(snapshot_json,'$[0].score'))
		FROM commercial_settlements WHERE server_id=? AND period_key=?`, realm, settlementKey).Scan(&settled, &frozen)
	if err != nil || !settled || frozen != "51840" {
		t.Fatalf("MySQL settled=%t frozen score=%s error=%v", settled, frozen, err)
	}
	stale := newDeliveryPaymentNotice(bCard.Role, "rank-after-freeze", "jade_648", 64800)
	at.set(ready.Add(time.Minute))
	stale.PaidAt, stale.IssuedAt = end.Add(-time.Minute), at.now()
	sendDeliveryPaymentNotice(t, fixture, stale).decode(t, http.StatusOK, 0, nil)
	verifyDeliveryRechargeScore(t, bRead, bCard.Role, 25920)
	verifyDeliveryRechargeScore(t, aRead, aCard.Role, 51840)
	t.Log("at grace expiry and a repeated Tick: champion granted roster and one claimable rank mail, runner-up received no rank payout, stored frozen score=51840; post-freeze paid notice did not change either rank")
}

func openDeliveryRechargeFixtureRealm(t *testing.T, ctx context.Context, db *sql.DB, opened time.Time) int64 {
	t.Helper()
	for region := int64(901); region >= 880; region-- {
		result, err := db.ExecContext(ctx, `INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at) VALUES(?,?,1,?)`,
			region, fmt.Sprintf("开服榜验收%d", region), opened.UTC())
		if err != nil {
			t.Fatal(err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		if rows == 1 {
			return region
		}
	}
	t.Fatal("no unused recharge fixture realm below 1001")
	return 0
}

func assertDeliveryRechargeNotSettled(t *testing.T, ctx context.Context, db *sql.DB, realm int64, key string) {
	t.Helper()
	var applied int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM commercial_settlements
		WHERE server_id=? AND period_key=? AND (settled=TRUE OR snapshot_json IS NOT NULL)`, realm, key).Scan(&applied)
	if err != nil || applied != 0 {
		t.Fatalf("recharge ranking settled before late confirmation ended: count=%d error=%v", applied, err)
	}
}
