package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pve"
)

type deliveryCampaignCatalog struct {
	Stages []struct {
		ID      int               `json:"id"`
		Chapter int               `json:"chapter_id"`
		Terrain string            `json:"terrain"`
		First   []inventory.Delta `json:"first_clear"`
		Repeat  []inventory.Delta `json:"repeat"`
	}
	Elite []struct {
		ID      int   `json:"id"`
		Chapter int   `json:"chapter_id"`
		Unlock  int   `json:"unlock_stage"`
		Target  int   `json:"target_general_id"`
		Power   int64 `json:"rec_power"`
	}
}

type deliveryFullEliteState struct {
	deliveryEliteBoss
	Chapter     int   `json:"chapter"`
	Power       int64 `json:"recommended_power"`
	PaidResets  int   `json:"paid_resets"`
	VIPFreeLeft int   `json:"vip_free_resets_remaining"`
	Count       int   `json:"challenge_count"`
}

type deliveryFullCampaignRules struct {
	Experience []int64 `json:"account_exp_to_next"`
	Main       struct {
		Stamina       int64 `json:"stamina_per_stage"`
		Experience    int64 `json:"repeat_exp_per_stamina"`
		FirstStamina  int64 `json:"first_clear_stamina"`
		StagesChapter int   `json:"stages_per_chapter"`
		Tutorial      struct {
			Stage int `json:"stage_id"`
		} `json:"tutorial_loan"`
	} `json:"main_campaign"`
	Elite struct {
		Stamina       int64             `json:"stamina_per_challenge"`
		Experience    int64             `json:"exp_per_stamina"`
		Attempts      int               `json:"daily_free_attempts_per_boss"`
		ShardRange    [2]int64          `json:"blue_shard_drop_range"`
		Extras        []inventory.Delta `json:"extra_independent_drops"`
		ResetPrices   []int64           `json:"reset_gold"`
		ResetAttempts int               `json:"attempts_per_reset"`
	} `json:"elite_campaign"`
}

func TestRealCampaignAllChaptersAndEliteBosses(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	c, login, card := createDeliveryRole(t, base, 1001, "chaprun")
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "full-campaign-trial-skip"})
	roster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	const fixtureLevel, fixtureVIP = 190, 7
	seedDeliveryDailyRole(t, db, card.Role, fixtureLevel, fixtureVIP, roster)
	saveDeliveryFormation(t, c, "full-campaign-formation", len(roster), 6401)
	assets, _ := openDeliverySpecialAssets(t, db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const pills = 12
	if err := assets.ApplyWithReason(ctx, card.Role, "delivery:campaign-stamina", "delivery.fixture",
		[]inventory.Delta{{Asset: "stamina_pill", Amount: pills}}); err != nil {
		t.Fatal(err)
	}
	beforeOpen := c.balances(t)
	c.post("inventory.open", struct {
		RequestID string `json:"request_id"`
		inventory.OpenRequest
	}{"full-campaign-open-stamina", inventory.OpenRequest{Asset: "stamina_pill", Quantity: pills}}).
		decode(t, http.StatusOK, 0, nil)
	before := c.balances(t)
	if before["stamina"] != beforeOpen["stamina"]+pills*60 || before["stamina_pill"] != beforeOpen["stamina_pill"]-pills {
		t.Fatal("the public inventory operation did not settle the fixture stamina pills")
	}

	var cfg deliveryCampaignCatalog
	var rules deliveryFullCampaignRules
	readFullCampaignConfig(t, "campaign.json", &cfg)
	readFullCampaignConfig(t, "pve_dungeons.json", &rules)
	if len(cfg.Stages) != 400 || len(cfg.Elite) != 40 || len(rules.Experience) < fixtureLevel {
		t.Fatalf("unexpected campaign catalog sizes: stages=%d elite=%d levels=%d", len(cfg.Stages), len(cfg.Elite), len(rules.Experience))
	}
	var ceiling int64
	for _, cost := range rules.Experience {
		ceiling += cost
	}
	start := readFullCampaignAccount(t, c)
	if start.MainClears != 0 || start.Level != fixtureLevel || start.VIP != fixtureVIP {
		t.Fatalf("invalid fresh progression fixture: clears=%d level=%d vip=%d", start.MainClears, start.Level, start.VIP)
	}
	c.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 2, RequestID: "full-campaign-out-of-order"}).
		decode(t, http.StatusConflict, 43002, nil)
	var initial []deliveryFullEliteState
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, pve.Command{Mode: "elite", Action: "list"}), &initial)
	if len(initial) != len(cfg.Elite) {
		t.Fatalf("elite list returned %d of %d configured bosses", len(initial), len(cfg.Elite))
	}
	for i, row := range initial {
		boss := cfg.Elite[i]
		if row.Boss != boss.ID || row.Chapter != boss.Chapter || row.UnlockStage != boss.Unlock || row.GeneralID != boss.Target ||
			row.Power != boss.Power || row.Unlocked || row.Stars != 0 || row.Remaining != rules.Elite.Attempts {
			t.Fatalf("fresh elite boss %d metadata disagrees with configuration: %+v", boss.ID, row)
		}
	}

	stars := make([]uint8, len(cfg.Stages))
	eliteStars := make([]int, len(cfg.Elite))
	totalAwards := make(map[string]int64)
	var totalXP int64
	var lastFight, lastElite pve.Result
	var lastFightCmd, lastEliteCmd pve.Command
	bosses := 0
	for i, stage := range cfg.Stages {
		if stage.ID != i+1 || stage.Chapter != i/rules.Main.StagesChapter+1 {
			t.Fatalf("campaign stage %d is out of configured order", stage.ID)
		}
		cmd := pve.Command{Mode: "campaign", Action: "fight", Stage: stage.ID, RequestID: fmt.Sprintf("full-campaign-%d", stage.ID)}
		if stage.ID == rules.Main.Tutorial.Stage {
			started := readTutorialAttempt(t, c, pve.Command{Mode: "campaign", Action: "start", Stage: stage.ID, RequestID: "full-campaign-loan"})
			ignited := readTutorialAttempt(t, c, pve.Command{Mode: "campaign", Action: "ignite", Stage: stage.ID,
				RequestID: "full-campaign-ignite", Reference: started.Reference})
			if !ignited.Active || !ignited.Loan || !ignited.Ignited || ignited.Reference == "" {
				t.Fatalf("campaign tutorial snapshot was not ignited: %+v", ignited)
			}
			cmd.Reference = ignited.Reference
		}
		if bosses < len(cfg.Elite) && stage.ID == cfg.Elite[bosses].Unlock {
			c.post("pve.command", pve.Command{Mode: "elite", Action: "challenge", Stage: cfg.Elite[bosses].ID,
				RequestID: fmt.Sprintf("full-elite-locked-%d", cfg.Elite[bosses].ID)}).decode(t, http.StatusConflict, 43002, nil)
		}
		reply := readDeliverySpecialPVE(t, c, cmd)
		var fought struct {
			deliverySettlement
			Stamina int64 `json:"stamina"`
		}
		decodeTutorialData(t, reply, &fought)
		verifyFullCampaignReplay(t, reply, "pve_main", stage.ID, roster)
		var wantXP int64
		var wantAwards []inventory.Delta
		for _, reward := range stage.First {
			if reward.Asset == "account_exp" {
				wantXP += reward.Amount
			} else {
				wantAwards = append(wantAwards, reward)
			}
		}
		if fought.Stage != stage.ID || fought.Outcome != "win" || !fought.FirstClear || fought.BestStars < 1 || fought.BestStars > 3 ||
			fought.Stamina != rules.Main.FirstStamina || fought.Experience != wantXP || !slices.Equal(reply.Rewards, wantAwards) ||
			reply.Presentation.Terrain != stage.Terrain {
			t.Fatalf("campaign stage %d settlement mismatch: %+v rewards=%+v terrain=%q", stage.ID, fought, reply.Rewards, reply.Presentation.Terrain)
		}
		stars[i] = uint8(fought.BestStars)
		totalXP += wantXP
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(cmd.Mode, cmd.RequestID, "rewards"), wantAwards)
		for _, reward := range wantAwards {
			totalAwards[reward.Asset] += reward.Amount
		}
		lastFightCmd, lastFight = cmd, reply
		if stage.ID == rules.Main.Tutorial.Stage {
			fireEvents := 0
			for _, event := range reply.Replay.Events {
				if event.SkillLabel == "上风口火攻" {
					fireEvents++
				}
			}
			t.Logf("campaign stage %d: start and ignite acknowledged; fire replay events=%d", stage.ID, fireEvents)
		}
		if stage.ID%rules.Main.StagesChapter == 0 {
			verifyDeliverySpecialRetry(t, c, cmd, reply)
			t.Logf("campaign chapter=%d stage=%d: victory with %d stars in %d ticks, experience=%d, ledger=%+v",
				stage.Chapter, stage.ID, fought.BestStars, reply.Replay.TotalTicks, fought.Experience, wantAwards)
		}
		if bosses >= len(cfg.Elite) || stage.ID != cfg.Elite[bosses].Unlock {
			continue
		}
		boss := cfg.Elite[bosses]
		elite := pve.Command{Mode: "elite", Action: "challenge", Stage: boss.ID, RequestID: fmt.Sprintf("full-elite-%d", boss.ID)}
		reward := readDeliverySpecialPVE(t, c, elite)
		var beaten deliveryFullEliteState
		decodeTutorialData(t, reward, &beaten)
		verifyFullCampaignReplay(t, reward, "pve_elite", boss.ID, roster)
		if !beaten.Won || !beaten.Unlocked || beaten.Stars < 1 || beaten.Stars > 3 || beaten.Boss != boss.ID ||
			beaten.Chapter != boss.Chapter || beaten.UnlockStage != boss.Unlock || beaten.GeneralID != boss.Target || beaten.Power != boss.Power ||
			beaten.Remaining != rules.Elite.Attempts-1 || beaten.Count != 1 || beaten.Experience != rules.Elite.Stamina*rules.Elite.Experience {
			t.Fatalf("elite boss %d settlement mismatch: %+v", boss.ID, beaten)
		}
		verifyFullEliteRewards(t, reward.Rewards, boss.Target, 1, rules)
		verifyDeliverySpecialRetry(t, c, elite, reward)
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(elite.Mode, elite.RequestID, "reward"), reward.Rewards)
		for _, give := range reward.Rewards {
			totalAwards[give.Asset] += give.Amount
		}
		totalXP += beaten.Experience
		eliteStars[bosses] = beaten.Stars
		bosses++
		lastEliteCmd, lastElite = elite, reward
		t.Logf("elite boss=%d chapter=%d unlock=%d target=%d: victory with %d stars in %d ticks, attempts=%d, experience=%d, ledger=%+v",
			boss.ID, boss.Chapter, boss.Unlock, boss.Target, beaten.Stars, reward.Replay.TotalTicks, beaten.Remaining, beaten.Experience, reward.Rewards)
	}
	if bosses != len(cfg.Elite) {
		t.Fatalf("cleared only %d/%d configured elite bosses", bosses, len(cfg.Elite))
	}
	after := c.balances(t)
	if after["stamina"] != before["stamina"]-int64(bosses)*rules.Elite.Stamina {
		t.Fatalf("campaign first clears must be free and each elite win must debit once: stamina %d→%d", before["stamina"], after["stamina"])
	}
	for asset, amount := range totalAwards {
		if after[asset]-before[asset] != amount {
			t.Fatalf("net %s=%d, expected %d from first-clear and elite receipts", asset, after[asset]-before[asset], amount)
		}
	}

	c = reloginTutorialRole(t, c, login, card)
	final := readFullCampaignAccount(t, c)
	if final.MainClears != len(cfg.Stages) || final.Experience != min(ceiling, start.Experience+totalXP) || final.Stamina != after["stamina"] {
		t.Fatalf("relogin account progress differs: stages=%d xp=%d stamina=%d", final.MainClears, final.Experience, final.Stamina)
	}
	var storedCampaign struct{ Stars []uint8 }
	readDeliverySpecialState(t, db, card.Role, "campaign", "stars", &storedCampaign)
	if !slices.Equal(stars, storedCampaign.Stars) {
		t.Fatal("MySQL campaign stars differ from actual battle receipts")
	}
	var campaign []deliveryStage
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "list"}), &campaign)
	if len(campaign) != len(stars) {
		t.Fatalf("campaign progress restored %d of %d stages", len(campaign), len(stars))
	}
	for i, row := range campaign {
		if row.ID != i+1 || row.Stars != int(stars[i]) || !row.CanEnter {
			t.Fatalf("campaign stage %d failed to restore: %+v", i+1, row)
		}
	}
	var storedElite struct {
		Bosses map[int]struct{ Stars, Used int }
	}
	readDeliverySpecialState(t, db, card.Role, "elite", "progress", &storedElite)
	var restoredElite []deliveryFullEliteState
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, pve.Command{Mode: "elite", Action: "list"}), &restoredElite)
	if len(storedElite.Bosses) != bosses || len(restoredElite) != bosses {
		t.Fatal("not all elite boss records restored after sign-in")
	}
	for i, row := range restoredElite {
		if durable := storedElite.Bosses[i+1]; row.Boss != i+1 || row.Stars != eliteStars[i] || !row.Unlocked ||
			row.Remaining != rules.Elite.Attempts-1 || durable.Stars != row.Stars || durable.Used != 1 {
			t.Fatalf("elite boss %d did not restore correctly: %+v", i+1, row)
		}
	}
	verifyDeliverySpecialReceipt(t, c, lastFightCmd, lastFight)
	verifyDeliverySpecialReceipt(t, c, lastEliteCmd, lastElite)
	t.Logf("role=%d restored %d campaign stages in %d chapters and %d elite bosses; stamina=%d→%d, xp=%d+%d capped at %d→%d, reward assets=%d; final receipts preserved",
		card.RoleID, final.MainClears, len(cfg.Stages)/rules.Main.StagesChapter, bosses, before["stamina"], final.Stamina,
		start.Experience, totalXP, ceiling, final.Experience, len(totalAwards))

	campaignSweep := pve.Command{Mode: "campaign", Action: "sweep", Stage: lastFightCmd.Stage, RequestID: "full-campaign-last-sweep"}
	if stars[len(stars)-1] != 3 {
		t.Fatalf("campaign stage %d did not earn the required three stars for high-stage sweep", campaignSweep.Stage)
	}
	mutation := readDeliverySpecialPVE(t, c, campaignSweep)
	verifyDeliverySpecialRetry(t, c, campaignSweep, mutation)
	var swept deliverySettlement
	decodeTutorialData(t, mutation, &swept)
	repeat := cfg.Stages[len(cfg.Stages)-1].Repeat
	if swept.FirstClear || swept.Stage != campaignSweep.Stage || swept.Outcome != "sweep" || swept.Experience != rules.Main.Stamina*rules.Main.Experience ||
		mutation.Replay != nil || !slices.Equal(repeat, mutation.Rewards) {
		t.Fatalf("high-stage campaign sweep did not settle repeat rewards: %+v", swept)
	}
	checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(campaignSweep.Mode, campaignSweep.RequestID, "rewards"), repeat)
	if stamina := readFullCampaignAccount(t, c).Stamina; stamina != final.Stamina-rules.Main.Stamina {
		t.Fatalf("campaign high-stage sweep left wrong stamina: %d", stamina)
	}
	t.Logf("campaign stage=%d sweep consumed %d stamina and granted repeat rewards once: %+v", swept.Stage, rules.Main.Stamina, repeat)
	lastBoss := cfg.Elite[len(cfg.Elite)-1]
	verifyFullEliteResetAndSweep(t, c, lastBoss.ID, eliteStars[len(eliteStars)-1], lastBoss.Target, rules)
}

func readFullCampaignConfig(t *testing.T, name string, value any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "configs", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, value); err != nil {
		t.Fatal(err)
	}
}

func readFullCampaignAccount(t *testing.T, c deliveryRequestClient) account.Status {
	t.Helper()
	var status account.Status
	c.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	return status
}

func verifyFullCampaignReplay(t *testing.T, result pve.Result, scene string, stage int, roster []int) {
	t.Helper()
	if result.Replay == nil || result.Replay.WinnerSide != 0 || result.Replay.TotalTicks <= 0 || len(result.Replay.Events) == 0 ||
		result.Presentation == nil || result.Presentation.SceneType != scene || result.Presentation.ConfigVersion == "" {
		t.Fatalf("%s stage %d is missing a confirmed victory and playback", scene, stage)
	}
	var attackers []int
	defenders := 0
	for _, actor := range result.Presentation.InitialUnits {
		if actor.Side == 0 {
			attackers = append(attackers, actor.GeneralID)
		} else {
			defenders++
		}
	}
	slices.Sort(attackers)
	wanted := slices.Clone(roster)
	slices.Sort(wanted)
	if !slices.Equal(attackers, wanted) || defenders == 0 {
		t.Fatalf("%s stage %d playback roster mismatch: attackers=%v defenders=%d", scene, stage, attackers, defenders)
	}
}

func verifyFullEliteRewards(t *testing.T, rewards []inventory.Delta, target, count int, rules deliveryFullCampaignRules) {
	t.Helper()
	key := fmt.Sprintf("general_shard_%d", target)
	if len(rewards) == 0 || rewards[0].Asset != key || rewards[0].Amount < int64(count)*rules.Elite.ShardRange[0] ||
		rewards[0].Amount > int64(count)*rules.Elite.ShardRange[1] {
		t.Fatalf("elite target %d did not drop its configured shards: %+v", target, rewards)
	}
	for _, reward := range rewards[1:] {
		i := slices.IndexFunc(rules.Elite.Extras, func(extra inventory.Delta) bool { return extra.Asset == reward.Asset })
		if i < 0 || reward.Amount <= 0 || reward.Amount > rules.Elite.Extras[i].Amount*int64(count) || reward.Amount%rules.Elite.Extras[i].Amount != 0 {
			t.Fatalf("elite target %d gave an unconfigured supplemental reward: %+v", target, reward)
		}
	}
}

func verifyFullEliteResetAndSweep(t *testing.T, c deliveryRequestClient, boss, stars, target int, rules deliveryFullCampaignRules) {
	t.Helper()
	before := c.balances(t)
	free := pve.Command{Mode: "elite", Action: "reset", Stage: boss - 1, RequestID: "full-elite-free-reset"}
	freeResult := readDeliverySpecialPVE(t, c, free)
	verifyDeliverySpecialRetry(t, c, free, freeResult)
	var reset deliveryFullEliteState
	decodeTutorialData(t, freeResult, &reset)
	if reset.PaidResets != 0 || reset.VIPFreeLeft != 0 || reset.Remaining != rules.Elite.Attempts-1+rules.Elite.ResetAttempts ||
		c.balances(t)["gold"] != before["gold"] {
		t.Fatalf("elite free reset did not apply once: %+v", reset)
	}
	var paid int64
	for i, cost := range rules.Elite.ResetPrices {
		cmd := pve.Command{Mode: "elite", Action: "reset", Stage: boss, RequestID: fmt.Sprintf("full-elite-paid-reset-%d", i+1)}
		result := readDeliverySpecialPVE(t, c, cmd)
		verifyDeliverySpecialRetry(t, c, cmd, result)
		decodeTutorialData(t, result, &reset)
		paid += cost
		if reset.PaidResets != i+1 || reset.VIPFreeLeft != 0 || reset.Remaining != rules.Elite.Attempts-1+(i+1)*rules.Elite.ResetAttempts ||
			c.balances(t)["gold"] != before["gold"]-paid {
			t.Fatalf("elite paid reset %d did not settle exactly once: %+v", i+1, reset)
		}
	}
	c.post("pve.command", pve.Command{Mode: "elite", Action: "reset", Stage: boss, RequestID: "full-elite-reset-exhausted"}).
		decode(t, http.StatusConflict, 43003, nil)

	cmd := pve.Command{Mode: "elite", Action: "sweep", Stage: boss, Count: 2, RequestID: "full-elite-last-sweep"}
	if stars != 3 {
		t.Fatalf("elite boss %d did not earn the required three stars for sweep", boss)
	}
	result := readDeliverySpecialPVE(t, c, cmd)
	verifyDeliverySpecialRetry(t, c, cmd, result)
	var swept deliveryFullEliteState
	decodeTutorialData(t, result, &swept)
	after := c.balances(t)
	verifyFullEliteRewards(t, result.Rewards, target, cmd.Count, rules)
	if !swept.Won || swept.Boss != boss || swept.Count != cmd.Count || swept.Remaining != reset.Remaining-cmd.Count ||
		swept.Experience != int64(cmd.Count)*rules.Elite.Stamina*rules.Elite.Experience ||
		after["stamina"] != before["stamina"]-int64(cmd.Count)*rules.Elite.Stamina || result.Replay != nil {
		t.Fatalf("elite boss %d batch sweep settlement mismatch: %+v", boss, swept)
	}
	for _, reward := range result.Rewards {
		if after[reward.Asset]-before[reward.Asset] != reward.Amount {
			t.Fatalf("elite boss %d sweep reward applied incorrectly: %+v", boss, reward)
		}
	}
	t.Logf("elite boss=%d sweep count=%d, stamina=%d→%d, attempts=%d→%d; one shared free reset and %v paid resets applied once, further reset rejected",
		boss, swept.Count, before["stamina"], after["stamina"], reset.Remaining, swept.Remaining, rules.Elite.ResetPrices)
}
