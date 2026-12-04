package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/imperial"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/sandtable"
)

func TestRealDeliveryUnitySandtableField(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_SEASON") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_SEASON to run the isolated Unity scenario")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		actor, other := run.roles[0], run.roles[1]
		actorAPI := actor.use(run.harness)
		otherAt := runDeliverySandtable(t, other.use(run.harness), sandtable.Command{Action: "status"}).Player.Base
		path := runDeliverySandtable(t, actorAPI, sandtable.Command{Action: "route", Team: 1, Node: int(otherAt)})
		if len(path.Route) == 0 {
			t.Fatal("formal starting route to another seat missing")
		}
		const listen = "127.0.0.1:18096"
		const fixture = "unity-18096-sandtable-field.json"
		serveDeliveryUnityRealm(t, listen, base.base, run.harness.URL, run.clock, "sandtable.command")
		client := actor.route
		client.base = "http://" + listen
		exportDeliveryWindowsRole(t, fixture, client, actor.login, actor.card, map[string]any{"node": path.Route[0]})
		runDeliveryUnitySeason(t, client.base, fixture, "SandtableFieldUsesFormalRouteMarchAndRecall", "batch4-sandtable-field-formal.xml")
		actor.route = reloginTutorialRole(t, actor.route, actor.login, actor.card)
		actorAPI = actor.use(run.harness)
		after := runDeliverySandtable(t, actorAPI, sandtable.Command{Action: "status"})
		if after.Player == nil {
			t.Fatal("formal sandtable field returned no player after march and recall")
		}
		if after.Player.Teams[0].Arrival != 0 || after.Player.Grain != 295 || after.Revision < 2 {
			t.Fatalf("formal sandtable field did not keep the march/recall deductions, grain=%d revision=%d", after.Player.Grain, after.Revision)
		}
		t.Logf("Unity world→observation tower→sandtable lobby→room; route to %d, 10 grain for march, 5 recalled; MySQL-backed state revision %d", path.Route[0], after.Revision)
	})
}

func TestRealDeliveryUnityImperialField(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_SEASON") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_SEASON to run the isolated Unity scenario")
	}
	runDeliveryImperialRankedFinalAndAuction(t, nil, func(actor deliverySeasonRole, harness string, now *deliverySeasonClock,
		final time.Time, tick func(time.Time)) {
		const listen = "127.0.0.1:18094"
		const fixture = "unity-18094-imperial-field.json"
		tick(final)
		upstream := actor.route.base
		c := actor.route
		c.base = harness
		var camps map[int64]string
		doDeliveryLegionWrite(t, c, imperial.Command{Action: "camp", Index: 1, RequestID: "unity-final-camp"}, &camps)
		serveDeliveryUnityRealm(t, listen, upstream, harness, now, "imperial.command")
		client := actor.route
		client.base = "http://" + listen
		exportDeliveryWindowsRole(t, fixture, client, actor.login, actor.card, nil)
		runDeliveryUnitySeason(t, client.base, fixture, "ImperialFieldUsesFormalDeploymentEquipmentAndMarch", "batch4-imperial-field-formal.xml")
		c = reloginTutorialRole(t, actor.route, actor.login, actor.card)
		c.base = harness
		view := readDeliveryImperialEvent(t, c)
		if view.Room == nil {
			t.Fatal("imperial room was not restored after real login")
		}
		team := view.Room.Teams[actor.card.Role.RoleID]
		if team.At != "camp1" || team.Moving != "supply1" || team.Equipment != "ram" {
			t.Fatalf("Unity's formal deployment, equipment and movement did not persist: %+v", team)
		}
		t.Logf("Unity main city→legion building→imperial lobby→final: official camp1 deployment, ram equipment, supply1 march and server-backed relogin")
	})
}

func serveDeliveryUnityRealm(t *testing.T, listen, base, overridden string, at *deliverySeasonClock, actions ...string) {
	t.Helper()
	listener, err := net.Listen("tcp4", listen)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", deliveryClockProxy(t, base, at))
	forward := deliveryClockProxy(t, overridden, at)
	for _, action := range actions {
		mux.Handle("/api/game/v1/"+action, forward)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

func deliveryClockProxy(t *testing.T, target string, at *deliverySeasonClock) *httputil.ReverseProxy {
	t.Helper()
	upstream, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.ModifyResponse = func(response *http.Response) error {
		if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
			return nil
		}
		defer response.Body.Close()
		var parsed map[string]json.RawMessage
		if err := json.NewDecoder(response.Body).Decode(&parsed); err != nil {
			return err
		}
		if parsed == nil {
			return fmt.Errorf("unexpected empty season HTTP envelope")
		}
		parsed["server_time"] = json.RawMessage(strconv.FormatInt(at.now().UnixMilli(), 10))
		body, err := json.Marshal(parsed)
		if err != nil {
			return err
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}
	return proxy
}

func runDeliveryUnitySeason(t *testing.T, address, fixture, test, filename string, extraFixture ...string) {
	t.Helper()
	project, err := filepath.Abs(filepath.Join("..", "..", "..", "sanguo-client"))
	if err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(project, "Logs", "DevelopmentCompletion", clock.Now().Format("2006-01-02"))
	result := filepath.Join(logs, filename)
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "unity", "test", project, "--mode", "PlayMode", "--filter",
		"Sanguo.Tests.Integration.FormalLoginSmokeTests."+test, "--output", result, "--timeout", "70")
	command.Env = append(os.Environ(), "SANGUO_API_BASE_URL="+address,
		"SANGUO_SEASON_FIELD_DELIVERY_FIXTURE="+filepath.Join(logs, "private", fixture))
	if len(extraFixture) == 2 {
		command.Env = append(command.Env, extraFixture[0]+"="+filepath.Join(logs, "private", extraFixture[1]))
	}
	details, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Unity season test failed; see %s\n%s\n%v", result, details, err)
	}
	recorded, err := os.Open(result)
	if err != nil {
		t.Fatal(err)
	}
	defer recorded.Close()
	var summary struct {
		Passed int `xml:"passed,attr"`
		Total  int `xml:"total,attr"`
	}
	if err := xml.NewDecoder(recorded).Decode(&summary); err != nil || summary.Total != 1 || summary.Passed != 1 {
		t.Fatalf("Unity did not actually pass the scenario: %+v, %v; see %s", summary, err, result)
	}
	t.Logf("Unity season results: %s", result)
}
