package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/activity"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func TestRealBatch5ActivityConfigReload(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BATCH5_HOT_", "http://127.0.0.1:18086", "sanguo_delivery_batch5_hot_test")
	evidence, err := filepath.Abs(filepath.Join("..", "..", "..", "sanguo-client", "Logs", "DevelopmentCompletion",
		clock.Now().Format("2006-01-02")))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(evidence, "batch5-hot-configs", "activities.json")
	serverLog := filepath.Join(evidence, "batch5-hot-gameserver.log")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { replaceDeliveryActivityFile(t, path, original) })
	var config struct {
		Activities []activity.Definition `json:"activities"`
	}
	if err := json.Unmarshal(original, &config); err != nil || len(config.Activities) == 0 {
		t.Fatalf("baseline config must contain the original activities: %v", err)
	}
	c, login, role := createDeliveryRole(t, base, 1001, "hotact")
	id := fmt.Sprintf("delivery_hot_%d", role.Role.RoleID)
	assertDeliveryActivityListed(t, c, id, "")

	def := activity.Definition{ID: id, Name: "热投放验证", Type: "task_ladder", Cycle: activity.Cycle{Type: "daily"},
		Options: deliveryReloadOptions(t, 17)}
	config.Activities = append(config.Activities, def)
	publish := func(expectedLog string) {
		t.Helper()
		raw, err := json.MarshalIndent(config, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		publishDeliveryActivityFile(t, path, serverLog, raw, expectedLog)
	}
	publish("activity catalog loaded")
	assertDeliveryActivityListed(t, c, id, def.Name)
	before := c.balances(t)
	reward := claimDeliveryActivity(t, c, id, "delivery_login_level", "activity-hot-claim",
		[]inventory.Delta{{Asset: "copper", Amount: 17}})
	verifyDeliverySpecialGrants(t, before, c.balances(t), []inventory.Delta{{Asset: "copper", Amount: 17}})
	t.Logf("watcher published %s; player HTTP listed, claimed and replayed the new activity", id)

	malformed := []byte(`{"activities":`)
	publishDeliveryActivityFile(t, path, serverLog, malformed, "activity catalog change rejected")
	assertDeliveryActivityListed(t, c, id, def.Name)
	verifyDeliveryActivityReceipt(t, c, reward)

	index := len(config.Activities) - 1
	config.Activities[index].Name = "热投放名称修改"
	publish("activity catalog loaded")
	assertDeliveryActivityListed(t, c, id, config.Activities[index].Name)
	t.Log("malformed JSON preserved the live list and receipt; a valid display-name-only update published")

	config.Activities[index].Options = deliveryReloadOptions(t, 999)
	config.Activities[index].Name = "必须被拒绝的权益修改"
	publish("changes existing rules; publish with a new ID")
	assertDeliveryActivityListed(t, c, id, "热投放名称修改")
	other, _, _ := createDeliveryRole(t, base, 1001, "hototh")
	view := deliveryActivityView(t, other, id)
	var visible struct {
		Tasks []struct {
			Rewards []inventory.Delta `json:"rewards"`
		} `json:"tasks"`
	}
	decodeDeliveryActivityView(t, view, &visible)
	if len(visible.Tasks) != 1 || !slices.Equal(visible.Tasks[0].Rewards, []inventory.Delta{{Asset: "copper", Amount: 17}}) {
		t.Fatalf("same-ID rejected rule change altered new-player rewards: %+v", visible.Tasks)
	}
	t.Log("same-ID reward change to 999 rejected atomically, new role still sees original 17")

	config.Activities = config.Activities[:index]
	publish("activity catalog loaded")
	assertDeliveryActivityListed(t, c, id, "")
	c.post("activity.command", activity.Command{Action: "claim", ActivityID: id, Key: "delivery_login_level", RequestID: "activity-hot-after-removal"}).
		decode(t, http.StatusNotFound, 49404, nil)
	c = reloginTutorialRole(t, c, login, role)
	verifyDeliveryActivityReceipt(t, c, reward)
	config.Activities = append(config.Activities, def)
	publish("activity catalog loaded")
	assertDeliveryActivityListed(t, c, id, def.Name)
	verifyDeliveryActivityReceipt(t, c, reward)
	c.post("activity.command", activity.Command{Action: "claim", ActivityID: id, Key: "delivery_login_level", RequestID: "activity-hot-after-restore"}).
		decode(t, http.StatusConflict, 49405, nil)
	checkDeliverySpecialLedger(t, db, role.Role, model.EventKey("activity.reward", reward.RequestID),
		[]inventory.Delta{{Asset: "copper", Amount: 17}})
	t.Log("removed activity disappeared and new claim returned HTTP 404/49404; existing receipt survived relogin and republishing, fresh duplicate claim HTTP 409/49405; MySQL has one 17-copper movement")

	publishDeliveryActivityFile(t, path, serverLog, original, "activity catalog loaded")
	assertDeliveryActivityListed(t, c, id, "")
}

func deliveryReloadOptions(t *testing.T, copper int64) json.RawMessage {
	t.Helper()
	newRule := struct {
		Tasks []struct {
			ID        string                 `json:"id"`
			Condition activity.ConditionExpr `json:"condition"`
			Rewards   []inventory.Delta      `json:"rewards"`
		} `json:"tasks"`
	}{}
	newRule.Tasks = append(newRule.Tasks, struct {
		ID        string                 `json:"id"`
		Condition activity.ConditionExpr `json:"condition"`
		Rewards   []inventory.Delta      `json:"rewards"`
	}{"delivery_login_level", activity.ConditionExpr{Rule: &activity.Rule{Operator: "state", Metric: "account_level", Target: 1}},
		[]inventory.Delta{{Asset: "copper", Amount: copper}}})
	result, err := json.Marshal(newRule)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func replaceDeliveryActivityFile(t *testing.T, path string, contents []byte) {
	t.Helper()
	temp := path + ".delivery-publish"
	if err := os.WriteFile(temp, contents, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, path); err != nil {
		t.Fatal(err)
	}
}

func publishDeliveryActivityFile(t *testing.T, config, path string, content []byte, expected string) {
	t.Helper()
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	replaceDeliveryActivityFile(t, config, content)
	digest := fmt.Sprintf("%x", sha256.Sum256(content))
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		raw, err := os.ReadFile(path)
		if err == nil && int64(len(raw)) >= before.Size() {
			for _, line := range strings.Split(string(raw[before.Size():]), "\n") {
				if strings.Contains(line, digest) && strings.Contains(line, expected) {
					t.Log(strings.TrimSpace(line))
					return
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("watcher did not log %q for %s", expected, digest)
}

func assertDeliveryActivityListed(t *testing.T, c deliveryRequestClient, id, name string) {
	t.Helper()
	var list activity.ListResult
	c.post("activity.command", activity.Command{Action: "list"}).decode(t, http.StatusOK, 0, &list)
	index := slices.IndexFunc(list.Activities, func(row activity.ActivityView) bool { return row.ID == id })
	if name == "" {
		if index >= 0 {
			t.Fatalf("unexpected published activity %q", id)
		}
		return
	}
	if index < 0 || list.Activities[index].Name != name {
		t.Fatalf("activity %s not present with name %q", id, name)
	}
}
