package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/sheji"
)

func TestPrepareDeliveryWindowsFreshSheji(t *testing.T) {
	if os.Getenv("SANGUO_TEST_IMPERIAL_EXPORT_SHEJI") != "1" {
		t.Skip("set SANGUO_TEST_IMPERIAL_EXPORT_SHEJI to create the isolated Unity Sheji role")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	c, login, card := createDeliveryRole(t, base, 1001, "uishji")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "sheji-unity-main-formation", 6, 6401)
	version := copyDeliveryConflictFormation(t, c, formation.Sheji, 6, "sheji-unity-mode-formation")
	var status, listing sheji.Result
	c.post("sheji.command", sheji.Command{Action: "status"}).decode(t, http.StatusOK, 0, &status)
	c.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &listing)
	i := slices.IndexFunc(listing.Cities, func(city sheji.CityView) bool { return city.Tier == "normal" && city.Owner == nil })
	if status.City != nil || status.Orders == nil || status.Orders.FreeNormalUsed || status.Orders.Quantity != 6 ||
		len(listing.Cities) != 100 || i < 0 || version <= 0 {
		t.Fatalf("Unity Sheji role must be a new owner with 100 cities and six initial orders: %+v", status)
	}
	t.Logf("Sheji role %d origin 1001 Lv190/VIP2, 6 preselected heroes, formation version %d, no owned city, first neutral cost 0, candidate city %d",
		card.Role.RoleID, version, listing.Cities[i].ID)
	exportDeliveryWindowsRole(t, "unity-18089-sheji-fresh.json", c, login, card,
		map[string]any{"level": 190, "vip": 2, "sheji_orders": status.Orders.Quantity, "neutral_city_id": listing.Cities[i].ID})
}

func TestPrepareDeliveryWindowsSpecialPVE(t *testing.T) {
	if os.Getenv("SANGUO_TEST_BATCH4_EXPORT_SPECIAL") != "1" {
		t.Skip("set SANGUO_TEST_BATCH4_EXPORT_SPECIAL to create the isolated Unity PVE role")
	}
	base, db := openDeliveryConflictRealm(t)
	c, login, card := createDeliveryRole(t, base, 1001, "unitypv")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "special-pve-unity-formation", 6, 6401)
	var demon, maze pve.Result
	c.post("pve.command", pve.Command{Mode: "demon_boss", Action: "status"}).decode(t, http.StatusOK, 0, &demon)
	c.post("pve.command", pve.Command{Mode: "bagua_maze", Action: "status"}).decode(t, http.StatusOK, 0, &maze)
	var d deliveryDemonView
	var m deliveryBaguaView
	decodeTutorialData(t, demon, &d)
	decodeTutorialData(t, maze, &m)
	if d.Remaining != 3 || d.Boss.ID == "" || m.Floor != 1 || m.Power <= 0 || len(m.Choices) == 0 {
		t.Fatalf("fresh special PVE does not have both modes available: demon=%+v maze=%+v", d, m)
	}
	t.Logf("Unity special PVE role=%d origin=%d: six heroes, demon=%s attempts=%d, maze floor=%d choices=%d",
		card.Role.RoleID, card.Role.OriginServerID, d.Boss.ID, d.Remaining, m.Floor, len(m.Choices))
	exportDeliveryWindowsRole(t, "unity-18084-special-pve.json", c, login, card, map[string]any{"level": 190, "vip": 2})
}

func exportDeliveryWindowsRole(t *testing.T, name string, c deliveryRequestClient, login deliveryCredentials,
	card account.RoleCard, prepared map[string]any) {
	t.Helper()
	dest, err := filepath.Abs(filepath.Join("..", "..", "..", "sanguo-client", "Logs", "DevelopmentCompletion",
		clock.Now().Format("2006-01-02"), "private", name))
	if err != nil {
		t.Fatal(err)
	}
	data := struct {
		GameURL  string              `json:"game_url"`
		Players  []deliveryChatLogin `json:"players"`
		Prepared map[string]any      `json:"prepared"`
	}{
		GameURL: c.base, Players: []deliveryChatLogin{{
			deliveryCredentials: login, Nickname: card.Nickname, RoleID: strconv.FormatInt(card.Role.RoleID, 10), OriginID: card.Role.OriginServerID,
		}}, Prepared: prepared,
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("private fixture saved at %s", dest)
}
