package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
)

// TestDeliveryMailRetentionAndProtectedGrants uses an isolated new role and the real ledger.
// SANGUO_TEST_DELIVERY_MAIL_HTTP=1 runs the same assertions through the deployed handler.
func TestDeliveryMailRetentionAndProtectedGrants(t *testing.T) {
	upstream := deliveryTarget(t)
	if upstream.String() != "http://127.0.0.1:18080" {
		t.Fatal("mail fixtures require http://127.0.0.1:18080")
	}
	db := openPlayerSystemsFixtureDB(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	client, _, created := createDeliveryRole(t, base, 1001, "mret")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newDeliveryPlayerSystems(t, ctx, db, created.Role, created.Nickname)

	now := clock.Now().UTC()
	repo := mail.NewMySQLRepo(db)
	older := mail.NewService(repo, f.assets, f.ids, func() time.Time { return now.AddDate(0, 0, -31) })
	current := mail.NewService(repo, f.assets, f.ids, func() time.Time { return now })
	const asset = "normal_recruit_token"
	const cap = 999_999_999_999_999
	initial, err := f.assets.Balance(ctx, f.role, inventory.Gold)
	if err != nil {
		t.Fatal(err)
	}
	grants := []inventory.Delta{{Asset: inventory.Gold, Amount: 11}, {Asset: asset, Amount: 1}}
	type sender func(context.Context, model.Role, string, string, []inventory.Delta) error
	for _, fixture := range []struct {
		send    sender
		key     string
		rewards []inventory.Delta
	}{
		{older.Enqueue, "expired-system", grants},
		{older.EnqueueRanked, "expired-rank", grants},
		{older.EnqueueSocial, "expired-social", nil},
		{older.EnqueuePurchase, "expired-paid-notice", nil},
		{older.EnqueuePurchase, "protected-purchase", grants},
		{older.EnqueueMerge, "protected-merge", grants},
		{older.Enqueue, "legacy-unknown", grants},
		{current.Enqueue, "active-system", nil},
	} {
		if err := fixture.send(ctx, f.role, fixture.key, fixture.key, fixture.rewards); err != nil {
			t.Fatal(err)
		}
	}
	f.unsetLegacyMailPolicy(t, ctx, "legacy-unknown")
	deployed := os.Getenv("SANGUO_TEST_DELIVERY_MAIL_HTTP") == "1"
	var handler *http.ServeMux
	if !deployed {
		handler = httptestMailHandler(ctx, current, f.role)
	}
	var page mail.Page
	reply := func(route string, payload any, status, code int, out any) {
		t.Helper()
		if deployed {
			client.post(route, payload).decode(t, status, code, out)
			return
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/game/v1/"+route, bytes.NewReader(body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var envelope deliveryEnvelope
		err = json.Unmarshal(rec.Body.Bytes(), &envelope)
		deliveryResponse{deliveryEnvelope: envelope, path: route, status: rec.Code, err: err}.decode(t, status, code, out)
	}
	reply("mail.list", struct{}{}, http.StatusOK, 0, &page)
	if len(page.Letters) != 4 || page.Next != "" {
		t.Fatalf("mail listing included expired rows or lost protected mail: %+v", page)
	}
	active := findPlayerLetter(t, page.Letters, "active-system")
	purchase := findPlayerLetter(t, page.Letters, "protected-purchase")
	merge := findPlayerLetter(t, page.Letters, "protected-merge")
	legacy := findPlayerLetter(t, page.Letters, "legacy-unknown")
	if active.Category != mail.CategorySystem || active.ExpiresAt == nil ||
		active.ExpiresAt.Sub(active.CreatedAt) != 30*24*time.Hour ||
		purchase.Category != mail.CategoryPurchase || purchase.ExpiresAt != nil ||
		merge.Category != mail.CategoryMerge || merge.ExpiresAt != nil || legacy.Category != "" || legacy.ExpiresAt != nil {
		t.Fatal("mail classification/expiration response differs from the contract")
	}
	ranked, rankErr := current.RankUnreadCount(ctx, f.role)
	ordinary, ordinaryErr := current.UnreadCount(ctx, f.role)
	if rankErr != nil || ordinaryErr != nil || ranked != 0 || ordinary != 4 {
		t.Fatalf("mail and unread visibility differ: %d/%d, %v/%v", ordinary, ranked, ordinaryErr, rankErr)
	}

	claim := func(id int64, status, code int, out any) {
		reply("mail.claim", struct {
			ID int64 `json:"mail_id,string"`
		}{id}, status, code, out)
	}
	var expiredID int64
	if err := f.db.QueryRowContext(ctx, `SELECT id FROM game_mail WHERE origin_server_id=? AND role_id=? AND request_id=?`,
		f.role.OriginServerID, f.role.RoleID, "expired-system").Scan(&expiredID); err != nil {
		t.Fatal(err)
	}
	claim(expiredID, http.StatusNotFound, 44004, nil)
	f.requireLedger(t, ctx, "mail:"+strconv.FormatInt(expiredID, 10), 0)
	stack, err := f.assets.Balance(ctx, f.role, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.assets.Apply(ctx, f.role, "retention-fill", []inventory.Delta{{Asset: asset, Amount: cap - stack}}); err != nil {
		t.Fatal(err)
	}
	protected := []mail.Letter{purchase, merge, legacy}
	for _, letter := range protected {
		claim(letter.ID, http.StatusConflict, 44010, nil)
		f.requireLedger(t, ctx, "mail:"+strconv.FormatInt(letter.ID, 10), 0)
	}
	balance, err := f.assets.Balance(ctx, f.role, inventory.Gold)
	if err != nil || balance != initial {
		t.Fatalf("protected claim credited a partial wallet reward: %d, %v", balance, err)
	}
	inventoryPage, err := f.assets.List(ctx, f.role, 0)
	if err != nil || len(inventoryPage.Overflow) != 0 {
		t.Fatalf("protected reward was moved to expiring overflow: %+v, %v", inventoryPage.Overflow, err)
	}
	if err := f.assets.Apply(ctx, f.role, "retention-make-space", []inventory.Delta{{Asset: asset, Amount: -3}}); err != nil {
		t.Fatal(err)
	}
	for _, letter := range protected {
		var claimed mail.Letter
		claim(letter.ID, http.StatusOK, 0, &claimed)
		if claimed.ClaimedAt == nil {
			t.Fatal("retry did not mark the protected mail claimed")
		}
		f.requireLedger(t, ctx, "mail:"+strconv.FormatInt(letter.ID, 10), 2)
	}
	claim(purchase.ID, http.StatusNotFound, 44004, nil)
	claim(merge.ID, http.StatusNotFound, 44004, nil)
	claim(legacy.ID, http.StatusOK, 0, nil)
	balance, err = f.assets.Balance(ctx, f.role, inventory.Gold)
	if err != nil || balance != initial+33 {
		t.Fatalf("protected claim retry total: %d, %v", balance, err)
	}
	t.Logf("isolated role %d, deployed HTTP=%t: expired categories filtered; 31-day purchase, merge and legacy attachments rejected on full stack, retained and claimed once after capacity reopened", f.role.RoleID, deployed)
}

func httptestMailHandler(ctx context.Context, mailbox *mail.Service, role model.Role) *http.ServeMux {
	mux := http.NewServeMux()
	mail.NewHandler(mailbox).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			next(w, r.WithContext(gamehttp.WithRole(ctx, role)))
		}
	})
	return mux
}

func (f deliveryPlayerSystems) unsetLegacyMailPolicy(t *testing.T, ctx context.Context, key string) {
	t.Helper()
	// 还原本次新建角色的一封测试邮件，模拟 0010 之前无来源和期限的记录。
	update, err := f.db.ExecContext(ctx, `UPDATE game_mail SET category=NULL,expires_at=NULL
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND request_id=?`,
		f.role.ServerID, f.role.OriginServerID, f.role.RoleID, key)
	checkFixtureRows(t, update, err, 1)
}
