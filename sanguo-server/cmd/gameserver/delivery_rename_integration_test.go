package main

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/snowflake"
)

type deliveryRenameRequest struct {
	RequestID string `json:"request_id"`
	Nickname  string `json:"nickname"`
}

func TestRealRoleRename(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryProfileDatabase(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	first, firstLogin, firstRole := createDeliveryRole(t, base, 1001, "renamea")
	second, secondLogin, secondRole := createDeliveryRole(t, base, 1001, "renameb")
	t.Logf("isolated rename roles: %d and %d", firstRole.RoleID, secondRole.RoleID)
	const route = "account.profile.rename"
	unique := strconv.FormatInt(time.Now().UnixNano(), 36)
	tail := unique[len(unique)-5:]
	target := "改" + tail + "Ａ"
	base.post(route, deliveryRenameRequest{"no-token", target}).decode(t, http.StatusUnauthorized, 40101, nil)
	first.post(route, deliveryRenameRequest{"no-card", target}).decode(t, http.StatusConflict, 1110, nil)
	var status account.Status
	first.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.Nickname != firstRole.Nickname || first.balances(t)["rename_card"] != 0 {
		t.Fatal("failed rename changed the nickname or card balance")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ids, err := snowflake.New(1020, clock.Now, snowflake.NewMySQLRepo(db, 1001).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	items, err := inventory.LoadCatalog(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	assets := inventory.NewService(inventory.NewMySQLRepo(db, ids), items)
	for _, role := range []account.RoleCard{firstRole, secondRole} {
		if err := assets.ApplyWithReason(ctx, role.Role, "delivery:rename-seed", "delivery.fixture",
			[]inventory.Delta{{Asset: "rename_card", Amount: 2}}); err != nil {
			t.Fatal(err)
		}
	}
	command := deliveryRenameRequest{"rename", "  " + target + "  "}
	var changed, replayed account.RoleCard
	first.post(route, command).decode(t, http.StatusOK, 0, &changed)
	first.post(route, command).decode(t, http.StatusOK, 0, &replayed)
	if changed.Role != firstRole.Role || changed.Nickname != target || changed != replayed || first.balances(t)["rename_card"] != 1 {
		t.Fatal("successful rename or replay did not retain the original role and single debit")
	}
	first.post(route, deliveryRenameRequest{"rename", target}).decode(t, http.StatusConflict, 1107, nil)
	second.post(route, deliveryRenameRequest{"normalized-conflict", "改" + tail + "a"}).decode(t, http.StatusConflict, 1106, nil)
	if second.balances(t)["rename_card"] != 2 {
		t.Fatal("normalized conflict charged the other role")
	}

	race := deliveryRenameRequest{"rename-race", "竞" + tail}
	type attempt struct {
		role     account.RoleCard
		response deliveryResponse
	}
	replies := make(chan attempt, 2)
	go func() { replies <- attempt{firstRole, first.post(route, race)} }()
	go func() { replies <- attempt{secondRole, second.post(route, race)} }()
	var winner account.RoleCard
	for range 2 {
		reply := <-replies
		if reply.response.status == http.StatusOK {
			if winner.RoleID != 0 {
				t.Fatal("both roles won the same nickname")
			}
			reply.response.decode(t, http.StatusOK, 0, &winner)
			if winner.Role != reply.role.Role || winner.Nickname != race.Nickname {
				t.Fatal("race winner received the wrong card")
			}
		} else {
			reply.response.decode(t, http.StatusConflict, 1106, nil)
		}
	}
	if winner.RoleID == 0 {
		t.Fatal("neither role won the nickname race")
	}
	first = reloginTutorialRole(t, first, firstLogin, firstRole)
	second = reloginTutorialRole(t, second, secondLogin, secondRole)
	for _, actor := range []struct {
		client deliveryRequestClient
		role   account.RoleCard
		cards  int64
	}{
		{first, changed, 1},
		{second, secondRole, 2},
	} {
		actor.client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
		expectedName := actor.role.Nickname
		if actor.role.RoleID == winner.RoleID {
			expectedName = winner.Nickname
			actor.cards--
		}
		if status.Role != actor.role.Role || status.Nickname != expectedName || actor.client.balances(t)["rename_card"] != actor.cards {
			t.Fatalf("re-login did not restore actor %d with card balance %d", actor.role.RoleID, actor.cards)
		}
	}
	var receipts, ledgerEntries, cardsSpent int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_account_commands
		WHERE origin_server_id=1001 AND role_id IN (?,?) AND JSON_CONTAINS_PATH(result_json,'one','$.renamed_role')`,
		firstRole.RoleID, secondRole.RoleID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(delta),0) FROM currency_ledger
		WHERE origin_server_id=1001 AND player_id IN (?,?) AND reason='account.profile.rename' AND currency_type='rename_card'`,
		firstRole.RoleID, secondRole.RoleID).Scan(&ledgerEntries, &cardsSpent); err != nil {
		t.Fatal(err)
	}
	if receipts != 2 || ledgerEntries != 2 || cardsSpent != -2 {
		t.Fatalf("rename SQL receipts=%d ledger entries=%d cards spent=%d", receipts, ledgerEntries, cardsSpent)
	}
	t.Logf("rename API: no-card rollback, folded-name collision, same-id replay/conflict and concurrent uniqueness verified; winner=%d, receipts=%d and ledger delta=%d", winner.RoleID, receipts, cardsSpent)
}

func openDeliveryProfileDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SANGUO_TEST_DELIVERY_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set SANGUO_TEST_DELIVERY_MYSQL_DSN for the isolated profile test database")
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil || parsed.DBName != "sanguo_delivery_batch1_test" || parsed.Net != "tcp" {
		t.Fatal("profile test requires the dedicated sanguo_delivery_batch1_test MySQL database")
	}
	host, port, err := net.SplitHostPort(parsed.Addr)
	if err != nil || !net.ParseIP(host).IsLoopback() || port != "3306" {
		t.Fatal("profile test requires the local MySQL endpoint on port 3306")
	}
	settings := &config.Config{MySQLDSN: dsn}
	if err := configureGameDatabase(settings); err != nil {
		t.Fatal("invalid profile test connection")
	}
	db, err := sql.Open("mysql", settings.MySQLDSN)
	if err != nil {
		t.Fatal("failed to open the profile test database")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}
