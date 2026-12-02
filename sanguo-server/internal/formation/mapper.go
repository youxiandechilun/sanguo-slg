// Package formation reads saved lineups. Combat never consumes a stat panel submitted by a player.
package formation

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
)

var ErrNotFound = errors.New("saved formation unavailable")
var ErrSession = errors.New("invalid session")

type World struct {
	Terrain       string `json:"terrain"`
	Weather       string `json:"weather"`
	AmbushSide    *int   `json:"ambush_side,omitempty"`
	SupplyCutSide *int   `json:"supply_cut_side,omitempty"`
}

type Team struct {
	Account       growth.Account
	Formation     growth.Formation
	Carry         map[string]battle.CarryState
	World         World
	Baked         []battle.SquadUnit
	ConfigVersion string
}

type slot struct {
	Row                 int                `json:"row"`
	Col                 int                `json:"col"`
	GeneralID           int                `json:"general_cfg_id"`
	StratagemID         *int               `json:"stratagem_id,omitempty"`
	StratagemLevel      int                `json:"stratagem_level,omitempty"`
	StratagemInstanceID *string            `json:"stratagem_instance_id,omitempty"`
	Carry               *battle.CarryState `json:"carry,omitempty"`
}

type lineup struct {
	Slots       []slot `json:"slots"`
	FormationID int    `json:"formation_id"`
	TreasureID  string `json:"treasure_id"`
	LegacyStars int    `json:"treasure_legacy_stars"`
	MountTrait  int    `json:"mount_trait"`
	Vanguard    int    `json:"vanguard_general_id"`
	Commander   int    `json:"commander_general_id"`
	World       World  `json:"world"`
}

func parseLineup(raw []byte) (lineup, error) {
	f, err := decodeLineup(raw)
	if err != nil {
		return f, err
	}
	if len(f.Slots) < 1 || len(f.Slots) > 6 {
		return f, fmt.Errorf("stored lineup requires 1 to 6 squads")
	}
	return f, nil
}

func decodeLineup(raw []byte) (lineup, error) {
	raw = bytes.TrimSpace(raw)
	var f lineup
	var err error
	if len(raw) > 0 && raw[0] == '[' {
		err = json.Unmarshal(raw, &f.Slots)
	} else {
		err = json.Unmarshal(raw, &f)
	}
	if err != nil {
		return f, fmt.Errorf("invalid stored lineup: %w", err)
	}
	return f, nil
}

// Both teams are read in one consistent transaction. In particular a gear transfer cannot be seen on both sides.
func readMatch(ctx context.Context, db *sql.DB, server int32, attacker, defender int64, mode string) ([2]Team, error) {
	var teams [2]Team
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return teams, err
	}
	defer tx.Rollback()
	for side, player := range []int64{attacker, defender} {
		teams[side], err = readTeam(ctx, tx, server, player, side, mode)
		if errors.Is(err, sql.ErrNoRows) {
			return teams, ErrNotFound
		}
		if err != nil {
			return teams, err
		}
	}
	return teams, tx.Commit()
}

func readTeam(ctx context.Context, tx *sql.Tx, server int32, player int64, side int, mode string) (Team, error) {
	var t Team
	var accountJSON, slotJSON []byte
	var level, day, nextStage int
	err := tx.QueryRowContext(ctx, `SELECT p.level, p.main_stage_id, p.global_growth, f.slots_json,
        GREATEST(1, DATEDIFF(DATE_ADD(UTC_TIMESTAMP(), INTERVAL 8 HOUR), DATE_ADD(s.opened_at, INTERVAL 8 HOUR)) + 1)
        FROM players p JOIN player_formations f ON f.server_id=p.server_id AND f.player_id=p.player_id
        JOIN game_servers s ON s.server_id=p.server_id
        WHERE p.server_id=? AND p.player_id=? AND f.mode=?`, server, player, mode).Scan(&level, &nextStage, &accountJSON, &slotJSON, &day)
	if err != nil {
		return t, err
	}
	if len(accountJSON) > 0 {
		if err = json.Unmarshal(accountJSON, &t.Account); err != nil {
			return t, fmt.Errorf("invalid stored account growth: %w", err)
		}
	}
	t.Account.Level = level
	t.Account.ClearedStage = max(t.Account.ClearedStage, nextStage-1)
	t.Account.ServerDay = day
	lineup, err := parseLineup(slotJSON)
	if err != nil {
		return t, err
	}
	t.World = lineup.World
	t.Formation = growth.Formation{Side: side, FormationID: lineup.FormationID, TreasureID: lineup.TreasureID, TreasureLegacyStars: lineup.LegacyStars, MountTrait: lineup.MountTrait, VanguardGeneralID: lineup.Vanguard, CommanderGeneralID: lineup.Commander}
	rows, err := tx.QueryContext(ctx, `SELECT id,general_cfg_id,star,level,break_tier,cultivation,passive_lv,ult_lv,stratagem_id,growth_json
        FROM player_generals WHERE server_id=? AND player_id=? ORDER BY general_cfg_id`, server, player)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	roster := make(map[int]growth.Hero)
	if t.Account.OwnedStars == nil {
		t.Account.OwnedStars = make(map[int]int)
	}
	if t.Account.PeakAwakening == nil {
		t.Account.PeakAwakening = make(map[int]int)
	}
	for rows.Next() {
		var id int64
		var gid, stars, lvl, divine, awake, passive, ult, strat int
		var raw []byte
		if err = rows.Scan(&id, &gid, &stars, &lvl, &divine, &awake, &passive, &ult, &strat, &raw); err != nil {
			return t, err
		}
		var hero growth.Hero
		if len(raw) > 0 {
			if err = json.Unmarshal(raw, &hero); err != nil {
				return t, fmt.Errorf("invalid stored hero %d: %w", gid, err)
			}
		}
		hero.UnitID = "g" + strconv.FormatInt(id, 10)
		hero.GeneralID, hero.Level, hero.Divine, hero.Awakening = gid, lvl, divine, awake
		hero.PassiveLevel, hero.UltimateLevel, hero.StratagemID = passive, ult, strat
		hero.Stars = stars
		t.Account.OwnedStars[gid] = hero.Stars
		t.Account.PeakAwakening[gid] = max(t.Account.PeakAwakening[gid], hero.Awakening)
		roster[gid] = hero
	}
	if err = rows.Err(); err != nil {
		return t, err
	}
	t.Carry = make(map[string]battle.CarryState)
	for _, sl := range lineup.Slots {
		hero, ok := roster[sl.GeneralID]
		if !ok {
			return t, fmt.Errorf("formation references unowned general %d", sl.GeneralID)
		}
		if sl.Row < 0 || sl.Row >= 3 || sl.Col < 0 || sl.Col >= 4 {
			return t, fmt.Errorf("invalid saved position")
		}
		hero.Slot = sl.Row*4 + sl.Col
		hero = legacyStratagem(hero, sl)
		t.Formation.Heroes = append(t.Formation.Heroes, hero)
		if sl.Carry != nil {
			t.Carry[hero.UnitID] = *sl.Carry
		}
	}
	return t, nil
}

func legacyStratagem(hero growth.Hero, selection slot) growth.Hero {
	if selection.StratagemID != nil && *selection.StratagemID != hero.StratagemID {
		hero.StratagemID = *selection.StratagemID
		hero.StratagemLevel = 0
		hero.StratagemInstanceID = ""
	}
	if selection.StratagemInstanceID != nil {
		hero.StratagemInstanceID = *selection.StratagemInstanceID
	}
	if selection.StratagemLevel != 0 {
		hero.StratagemLevel = selection.StratagemLevel
	}
	if hero.StratagemID != 0 && hero.StratagemLevel == 0 {
		hero.StratagemLevel = 1
	}
	return hero
}
