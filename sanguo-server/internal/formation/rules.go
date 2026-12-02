package formation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"sanguo-server/internal/growth"
)

type Rules struct {
	Presets []Mode `json:"presets"`
	Grid    struct {
		Lanes    int `json:"lanes"`
		Cols     int `json:"cols"`
		Capacity int `json:"capacity"`
		Minimum  int `json:"min_squads"`
	} `json:"grid"`
	Validation struct {
		DuplicateGeneral bool `json:"allow_duplicate_general_id"`
		DuplicateSlot    bool `json:"allow_duplicate_slot"`
		StratagemSlots   int  `json:"stratagem_slots_per_general"`
		ArenaMin         int  `json:"arena_defense_min_squads"`
		Sandtable        struct {
			Main            int  `json:"main"`
			Reserve         int  `json:"reserve"`
			MaxParallel     int  `json:"max_parallel"`
			UniqueGeneral   bool `json:"unique_general_instance_across_subteams"`
			UniqueStratagem bool `json:"unique_stratagem_instance_across_subteams"`
		} `json:"sandtable_subteams"`
	} `json:"validation"`
	Formations []struct {
		ID int `json:"id"`
	} `json:"formations"`
	rosterLimit int
}

func LoadRules(dir string) (*Rules, error) {
	b, err := os.ReadFile(filepath.Join(dir, "formation_rules.json"))
	if err != nil {
		return nil, err
	}
	var rules Rules
	if err := json.Unmarshal(b, &rules); err != nil {
		return nil, err
	}
	modes := []Mode{PVE, Arena, Sheji, Sandtable, Imperial}
	if len(rules.Presets) != len(modes) ||
		rules.Grid.Lanes != 3 || rules.Grid.Cols != 4 ||
		rules.Grid.Minimum < 1 || rules.Grid.Capacity < rules.Grid.Minimum || rules.Grid.Capacity > 6 ||
		rules.Validation.DuplicateGeneral || rules.Validation.DuplicateSlot || rules.Validation.StratagemSlots != 1 ||
		rules.Validation.ArenaMin < rules.Grid.Minimum || rules.Validation.ArenaMin > rules.Grid.Capacity ||
		rules.Validation.Sandtable.Main != 1 || rules.Validation.Sandtable.Reserve < 0 ||
		rules.Validation.Sandtable.MaxParallel != rules.Validation.Sandtable.Main+rules.Validation.Sandtable.Reserve ||
		rules.Validation.Sandtable.MaxParallel > 3 {
		return nil, fmt.Errorf("invalid formation grid or validation settings")
	}
	for _, mode := range modes {
		if !slices.Contains(rules.Presets, mode) {
			return nil, fmt.Errorf("missing formation preset %q", mode)
		}
	}
	generals, err := os.ReadFile(filepath.Join(dir, "generals.json"))
	if err != nil {
		return nil, err
	}
	var catalog []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(generals, &catalog); err != nil {
		return nil, err
	}
	if len(catalog) == 0 {
		return nil, fmt.Errorf("empty generals catalog")
	}
	rules.rosterLimit = len(catalog)
	return &rules, nil
}

func (r *Rules) validMode(mode Mode) bool {
	return slices.Contains(r.Presets, mode)
}

func (r *Rules) validateDraft(mode Mode, draft Draft) ([]int64, error) {
	limit := 1
	if mode == Sandtable {
		limit = r.Validation.Sandtable.MaxParallel
	}
	if !r.validMode(mode) || len(draft.Squads) > limit {
		return nil, ErrInvalid
	}
	var stratagems [18]int64
	count := 0
	var allHeroes [18]int64
	heroesCount := 0
	for _, squad := range draft.Squads {
		if len(squad.Members) > r.Grid.Capacity || squad.FormationID < 0 || squad.MountTrait < 0 ||
			(squad.FormationID != 0 && !slices.ContainsFunc(r.Formations, func(f struct {
				ID int `json:"id"`
			}) bool {
				return f.ID == squad.FormationID
			})) {
			return nil, ErrInvalid
		}
		var used uint16
		teamHeroStart, teamStratagemStart := heroesCount, count
		if mode == Sandtable && r.Validation.Sandtable.UniqueGeneral {
			teamHeroStart = 0
		}
		if mode == Sandtable && r.Validation.Sandtable.UniqueStratagem {
			teamStratagemStart = 0
		}
		for _, member := range squad.Members {
			if member.GeneralInstanceID <= 0 || member.StratagemInstanceID < 0 ||
				member.Row < 0 || member.Row >= r.Grid.Lanes || member.Col < 0 || member.Col >= r.Grid.Cols ||
				slices.Contains(allHeroes[teamHeroStart:heroesCount], member.GeneralInstanceID) {
				return nil, ErrInvalid
			}
			pos := uint16(1) << (member.Row*r.Grid.Cols + member.Col)
			if used&pos != 0 {
				return nil, ErrInvalid
			}
			used |= pos
			allHeroes[heroesCount] = member.GeneralInstanceID
			heroesCount++
			if member.StratagemInstanceID != 0 {
				if slices.Contains(stratagems[teamStratagemStart:count], member.StratagemInstanceID) {
					return nil, ErrInvalid
				}
				stratagems[count] = member.StratagemInstanceID
				count++
			}
		}
		teamHeroes := allHeroes[heroesCount-len(squad.Members) : heroesCount]
		if squad.CommanderInstanceID != 0 && !slices.Contains(teamHeroes, squad.CommanderInstanceID) ||
			squad.VanguardInstanceID != 0 && !slices.Contains(teamHeroes, squad.VanguardInstanceID) {
			return nil, ErrInvalid
		}
	}
	return slices.Clone(stratagems[:count]), nil
}

func (r *Rules) resolve(squad Squad, state roleState, stratagems map[int64]growth.PhysicalStratagem) (growth.Formation, error) {
	out := growth.Formation{
		FormationID: squad.FormationID, TreasureID: squad.TreasureID, MountTrait: squad.MountTrait,
		CommanderGeneralID: state.heroes[squad.CommanderInstanceID].GeneralID,
		VanguardGeneralID:  state.heroes[squad.VanguardInstanceID].GeneralID,
		Heroes:             make([]growth.Hero, 0, len(squad.Members)),
	}
	if squad.MountTrait != 0 && !slices.Contains(state.account.Mounts, squad.MountTrait) ||
		squad.TreasureID != "" && !slices.Contains(state.account.Treasures, squad.TreasureID) {
		return growth.Formation{}, ErrOwnership
	}
	for _, member := range squad.Members {
		hero, ok := state.heroes[member.GeneralInstanceID]
		if !ok {
			return growth.Formation{}, ErrOwnership
		}
		hero.Slot = member.Row*r.Grid.Cols + member.Col
		hero.StratagemID, hero.StratagemLevel, hero.StratagemInstanceID = 0, 0, ""
		if member.StratagemInstanceID != 0 {
			instance, found := stratagems[member.StratagemInstanceID]
			if !found || instance.ConfigID <= 0 || instance.Level < 1 {
				return growth.Formation{}, ErrOwnership
			}
			hero.StratagemID, hero.StratagemLevel = instance.ConfigID, instance.Level
			hero.StratagemInstanceID = strconv.FormatInt(instance.ID, 10)
		}
		out.Heroes = append(out.Heroes, hero)
	}
	return out, nil
}

func validWriteKey(key string) bool {
	if len(key) < 1 || len(key) > 128 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ':' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
