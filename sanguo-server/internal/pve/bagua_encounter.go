package pve

import (
	"fmt"
	"math"
	"strings"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type specialEncounters struct {
	*campaignTables
}

func loadSpecialEncounters(dir string) (specialEncounters, error) {
	tables, err := loadCampaignTables(dir)
	if err != nil {
		return specialEncounters{}, err
	}
	return specialEncounters{tables}, nil
}

func (c specialEncounters) demon(boss demonBoss) (battle.SquadUnit, error) {
	pattern, ok := c.templates[boss.Encounter]
	if !ok || boss.ID == "" || boss.Name == "" {
		return battle.SquadUnit{}, fmt.Errorf("invalid demon boss %q", boss.ID)
	}
	for i, troop := range pattern.Troops {
		if troop != boss.Troop {
			continue
		}
		g := c.generals[pattern.Generals[i]]
		if g.BaseHP <= 0 || g.BaseATK <= 0 || g.BaseDEF <= 0 || g.BaseSPD <= 0 {
			return battle.SquadUnit{}, fmt.Errorf("invalid demon roster template %d", g.ID)
		}
		var stat battle.StatBlock
		stat[battle.StatHP], stat[battle.StatATK], stat[battle.StatDEF], stat[battle.StatSPD] = g.BaseHP, g.BaseATK, g.BaseDEF, g.BaseSPD
		slot := pattern.Slots[i]
		return battle.SquadUnit{UnitID: boss.ID, Name: boss.Name, GeneralID: g.ID, Level: 1, Troop: troop, Row: slot / 4, Col: slot % 4, Stats: stat, PassiveLevel: 1, UltLevel: 1}, nil
	}
	return battle.SquadUnit{}, fmt.Errorf("encounter %q has no configured troop for demon boss %q", boss.Encounter, boss.ID)
}

func (c specialEncounters) mazeBossGeneral(gate string) int {
	for _, name := range []string{"赵云", "周瑜", "吕布"} {
		if !strings.HasSuffix(gate, name) {
			continue
		}
		target := "gold"
		if strings.Contains(gate, "破军") {
			target = "purple"
		}
		chosen := 0
		for _, general := range c.generals {
			if general.Quality == target && strings.HasSuffix(general.Name, name) && (chosen == 0 || general.ID < chosen) {
				chosen = general.ID
			}
		}
		return chosen
	}
	return 0
}

func specialUnlocked(player Player, level, openDay int) bool {
	return player.Level >= level && specialServerDay(player) >= openDay
}

func specialServerDay(player Player) int {
	return int(clock.DayStart(player.Now).Sub(clock.DayStart(player.OpenedAt))/(24*time.Hour)) + 1
}

func validSpecialRewards(rewards []inventory.Delta) bool {
	if len(rewards) == 0 {
		return false
	}
	for _, row := range rewards {
		if row.Asset == "" || row.Amount <= 0 {
			return false
		}
	}
	return true
}

const basisPoints = 10000

func multiplySpecial(amount int64, bp int64, nearest bool) int64 {
	if amount <= 0 || bp <= 0 {
		return 0
	}
	if bp > math.MaxInt64/basisPoints {
		return math.MaxInt64
	}
	whole, remainder := amount/basisPoints, amount%basisPoints
	frac := remainder * bp
	if nearest {
		frac += basisPoints / 2
	}
	frac /= basisPoints
	if whole > (math.MaxInt64-frac)/bp {
		return math.MaxInt64
	}
	return whole*bp + frac
}
