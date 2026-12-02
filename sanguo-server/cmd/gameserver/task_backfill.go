package main

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
)

type taskHistorySource struct {
	items    *inventory.Service
	progress *growth.MySQLRepo
	tower    *pve.MySQLRepo
}

func wireTaskBackfill(tasks *liveops.TaskService, db *sql.DB, ids *snowflake.Generator, assets *inventory.Service) {
	tasks.WithVerifiedHistory(taskHistorySource{items: assets, progress: growth.NewMySQLRepo(db), tower: pve.NewMySQLRepo(db, ids)})
}

func (s taskHistorySource) ReadVerifiedTasks(ctx context.Context, role model.Role) (liveops.VerifiedTaskHistory, error) {
	var result liveops.VerifiedTaskHistory
	highest, err := s.tower.HighestTowerFloor(ctx, role)
	if err != nil {
		return result, err
	}
	progress, err := s.progress.ReadOwnedProgress(ctx, role)
	if err != nil {
		return result, err
	}
	bag, err := s.items.List(ctx, role, 0)
	if err != nil {
		return result, err
	}
	result.TowerHighest = highest
	result.StratagemTypes = progress.StratagemTypes
	for _, hero := range progress.Generals {
		result.Generals = append(result.Generals, liveops.VerifiedTaskGeneral{ID: hero.ID, Level: hero.Level, EquippedStratagem: hero.StratagemID, EquipmentSlots: hero.EquipmentSlots})
	}
	for _, balance := range bag.Balances {
		if balance.Amount > 0 {
			if id, ok := existingStratagemTemplate(balance.Asset); ok {
				result.StratagemTypes = append(result.StratagemTypes, id)
			}
		}
	}
	return result, nil
}

func existingStratagemTemplate(item string) (int, bool) {
	code, ok := strings.CutPrefix(item, "stratagem_")
	if !ok {
		return 0, false
	}
	id, level, hasLevel := strings.Cut(code, "@")
	value, err := strconv.Atoi(id)
	if err != nil || value <= 0 || strconv.Itoa(value) != id {
		return 0, false
	}
	if hasLevel {
		rank, err := strconv.Atoi(level)
		if err != nil || rank < 1 || rank > 10 || strconv.Itoa(rank) != level {
			return 0, false
		}
	}
	return value, true
}
