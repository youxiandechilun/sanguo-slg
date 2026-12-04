package main

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pve"
)

type deliveryEliteBoss struct {
	Boss        int   `json:"boss"`
	UnlockStage int   `json:"unlock_stage"`
	GeneralID   int   `json:"target_general_id"`
	Unlocked    bool  `json:"unlocked"`
	Stars       int   `json:"stars"`
	Remaining   int   `json:"remaining_attempts"`
	Won         bool  `json:"won"`
	Experience  int64 `json:"account_exp_granted"`
}

func TestRealNaturalFirstElite(t *testing.T) {
	client := runTutorialToGuidedTenAndAFK(t, "trial_skip")
	readElite := func() []deliveryEliteBoss {
		t.Helper()
		var reply pve.Result
		client.post("pve.command", pve.Command{Mode: "elite", Action: "list"}).decode(t, http.StatusOK, 0, &reply)
		var bosses []deliveryEliteBoss
		decodeTutorialData(t, reply, &bosses)
		if len(bosses) != 40 || bosses[0].Boss != 1 || bosses[0].UnlockStage != 10 || bosses[0].GeneralID != 3101 {
			t.Fatalf("wrong elite catalog length=%d", len(bosses))
		}
		return bosses
	}
	challenge := pve.Command{Mode: "elite", Action: "challenge", Stage: 1, RequestID: "delivery-first-elite"}
	if readElite()[0].Unlocked {
		t.Fatal("first elite unlocked before stage 10")
	}
	client.post("pve.command", challenge).decode(t, http.StatusConflict, 43002, nil)
	clearTutorialCampaignStage(t, client, 9, "")
	clearTutorialCampaignStage(t, client, 10, "")
	if bosses := readElite(); !bosses[0].Unlocked || bosses[0].Remaining != 3 || bosses[1].Unlocked {
		t.Fatalf("bad elite eligibility after first chapter: %+v", bosses[:2])
	}
	fight := func() (pve.Result, deliveryEliteBoss, map[string]int64, map[string]int64) {
		t.Helper()
		start := client.balances(t)
		var result, retry pve.Result
		client.post("pve.command", challenge).decode(t, http.StatusOK, 0, &result)
		client.post("pve.command", challenge).decode(t, http.StatusOK, 0, &retry)
		var fought deliveryEliteBoss
		decodeTutorialData(t, result, &fought)
		if result.Replay == nil || result.Presentation == nil || !reflect.DeepEqual(result, retry) {
			t.Fatal("first elite is missing its replay, unit placements, or identical retry receipt")
		}
		after := client.balances(t)
		t.Logf("first elite: won=%t stars=%d ticks=%d attempts=%d stamina=%d→%d rewards=%+v",
			fought.Won, fought.Stars, result.Replay.TotalTicks, fought.Remaining, start["stamina"], after["stamina"], result.Rewards)
		return result, fought, start, after
	}
	result, fought, start, after := fight()
	if !fought.Won {
		if fought.Remaining != 3 || !reflect.DeepEqual(start, after) || len(result.Rewards) != 0 {
			t.Fatalf("elite defeat changed inventory or attempts: %+v", fought)
		}
		upgradeTutorialHero(t, client, 3401, 1, 4, "")
		upgradeTutorialHero(t, client, 3201, 1, 4, "")
		upgradeTutorialHero(t, client, 3401, 7, 1, "armor")
		upgradeTutorialHero(t, client, 3201, 7, 1, "weapon")
		upgradeTutorialHero(t, client, 3201, 7, 1, "armor")
		challenge.RequestID = "delivery-first-elite-after-growth"
		result, fought, start, after = fight()
	}
	if !fought.Won || fought.Stars < 1 || fought.Remaining != 2 || fought.Experience != 120 ||
		after["stamina"] != start["stamina"]-12 {
		t.Fatalf("natural elite victory or settlement not reached: %+v, final units=%+v", fought, result.Replay.FinalUnits)
	}
	target := slices.IndexFunc(result.Rewards, func(delta inventory.Delta) bool { return delta.Asset == "general_shard_3101" })
	if target < 0 || result.Rewards[target].Amount < 1 || result.Rewards[target].Amount > 2 {
		t.Fatalf("missing configured elite shard reward: %+v", result.Rewards)
	}
	for _, reward := range result.Rewards {
		if after[reward.Asset] != start[reward.Asset]+reward.Amount {
			t.Fatalf("elite reward did not settle once: %+v", reward)
		}
	}
	if readElite()[0].Remaining != 2 {
		t.Fatal("elite attempt count did not persist across the response")
	}
}
