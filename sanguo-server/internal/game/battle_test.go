package game

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
)

func testService(t *testing.T) *Server {
	t.Helper()
	store, err := gamedata.NewStore(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(&config.Config{ServerID: 1001}, store)
}

func postBattle(t *testing.T, url, token, body string) (int, simulationResult) {
	t.Helper()
	req, err := http.NewRequest("POST", url+"/api/game/v1/battle.simulate", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var reply struct {
		Code int
		Msg  string
		Data simulationResult
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &reply); err != nil {
		t.Fatalf("HTTP %d %s", res.StatusCode, raw)
	}
	if res.StatusCode != 200 {
		t.Logf("HTTP %d: %s", res.StatusCode, reply.Msg)
	}
	return res.StatusCode, reply.Data
}

func TestPublicSimulationUsesRosterAndEquipment(t *testing.T) {
	httpServer := httptest.NewServer(testService(t).Routes())
	defer httpServer.Close()
	body := `{"seed":71,"scene_type":"pve_main","attackers":[{"unit_id":"a","general_id":3201,"level":30,"row":0,"col":2}],"defenders":[{"unit_id":"b","general_id":3101,"level":30,"row":0,"col":3}]}`
	status, plain := postBattle(t, httpServer.URL, "", body)
	if status != 200 || plain.Source != "preview" || len(plain.ConfigVersion) != 64 {
		t.Fatalf("plain preview: %d", status)
	}
	run := func(body string) simulationResult {
		t.Helper()
		status, out := postBattle(t, httpServer.URL, "", body)
		if status != 200 {
			t.Fatalf("preview status %d", status)
		}
		return out
	}
	forged := strings.Replace(body, `"unit_id":"a"`, `"unit_id":"a","troop":"shield","name":"伪造","stats":[1,9999999999,1,1]`, 1)
	if !reflect.DeepEqual(plain, run(forged)) {
		t.Fatal("old client panel overrode server growth")
	}
	equipped := strings.Replace(body, `"unit_id":"a"`, `"unit_id":"a","stratagem_id":201,"stratagem_level":10`, 1)
	result := run(equipped)
	if reflect.DeepEqual(plain.Events, result.Events) {
		t.Fatal("equipping 201 failed to affect combat")
	}
	if !reflect.DeepEqual(result, run(equipped)) {
		t.Fatal("same seed did not reproduce every event")
	}
	if code, _ := postBattle(t, httpServer.URL, "", strings.Replace(body, "3201", "99999", 1)); code != 422 {
		t.Fatal("invalid general entered battle")
	}
	if code, _ := postBattle(t, httpServer.URL, "", `{"source":"saved","defender_player_id":42}`); code != 401 {
		t.Fatal("saved battle without identity")
	}
}

func TestSavedModeRejectsPartyOverride(t *testing.T) {
	s := httptest.NewServer(testService(t).Routes())
	defer s.Close()
	if status, _ := postBattle(t, s.URL, "opaque", `{"source":"saved","defender_player_id":9,"attackers":[{"general_id":3201,"stats":[1,2,3]}]}`); status != 400 {
		t.Fatal("mixed sources allowed")
	}
}

func TestSavedContinuationResultsAreSerializable(t *testing.T) {
	in := battle.UnitResult{UnitID: "g22", Side: 1, CarryState: battle.CarryState{HP: 0, Rage: 0}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out battle.UnitResult
	if err = json.Unmarshal(raw, &out); err != nil || out != in {
		t.Fatal("zero survivors incorrectly serialized")
	}
}
