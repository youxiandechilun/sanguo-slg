package gamedata

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
)

// BattleTables is published as one immutable generation; a match keeps its snapshot through its last tick.
type BattleTables struct {
	Rules   *battle.RuleSet
	Baker   *growth.Baker
	Version string
}

func loadBattleTables(dir, version string) (BattleTables, error) {
	rules, err := battle.LoadRules(dir)
	if err != nil {
		return BattleTables{}, fmt.Errorf("battle rules: %w", err)
	}
	baker, err := growth.Load(dir)
	if err != nil {
		return BattleTables{}, fmt.Errorf("growth config: %w", err)
	}
	return BattleTables{rules, baker, version}, nil
}

func configDigest(dir string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no configuration tables")
	}
	h := sha256.New()
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s:%d:", filepath.Base(path), len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Store) Battle() BattleTables { return s.current.Load().battle }

// EncounterCatalog returns the combat and roster data from one published generation.
func (s *Store) EncounterCatalog() (BattleTables, map[int]GeneralCfg) {
	current := s.current.Load()
	return current.battle, current.generals
}

// Roster shares the immutable roster for the current configuration version.
func (s *Store) Roster() map[int]GeneralCfg { return s.current.Load().generals }

// Cities shares the immutable city tiers for the current configuration version.
func (s *Store) Cities() []CityTierCfg { return s.current.Load().cityTiers }
