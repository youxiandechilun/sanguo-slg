package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
	"strconv"
	"strings"
)

// OwnedProgress exposes only persisted evidence useful for reconstructing achievements.
type OwnedProgress struct {
	Generals       []OwnedGeneralProgress
	StratagemTypes []int
}

type OwnedGeneralProgress struct {
	ID, Level, StratagemID int
	EquipmentSlots         []string
}

func (r *MySQLRepo) ReadOwnedProgress(ctx context.Context, role model.Role) (OwnedProgress, error) {
	const readHeroes = `SELECT g.general_cfg_id,g.level,g.stratagem_id,JSON_EXTRACT(g.growth_json,'$.equipment')
	 FROM player_generals g JOIN players p ON p.player_id=g.player_id AND p.server_id=g.server_id
	 WHERE p.player_id=? AND p.server_id=? AND p.origin_server_id=? ORDER BY g.general_cfg_id`
	executor := dbtx.Queryer(ctx, r.db)
	rows, err := executor.QueryContext(ctx, readHeroes, role.RoleID, role.ServerID, role.OriginServerID)
	if err != nil {
		return OwnedProgress{}, fmt.Errorf("read owned hero progress: %w", err)
	}
	defer rows.Close()
	var result OwnedProgress
	for rows.Next() {
		var hero OwnedGeneralProgress
		var raw []byte
		if err := rows.Scan(&hero.ID, &hero.Level, &hero.StratagemID, &raw); err != nil {
			return OwnedProgress{}, err
		}
		if len(raw) > 0 {
			var gear map[string]Piece
			if err := json.Unmarshal(raw, &gear); err != nil {
				return OwnedProgress{}, fmt.Errorf("decode owned equipment for general %d: %w", hero.ID, err)
			}
			for _, slot := range [...]string{"weapon", "helm", "armor", "boots"} {
				if gear[slot].Quality != "" {
					hero.EquipmentSlots = append(hero.EquipmentSlots, slot)
				}
			}
		}
		result.Generals = append(result.Generals, hero)
	}
	if err := rows.Err(); err != nil {
		return OwnedProgress{}, err
	}
	if err := rows.Close(); err != nil {
		return OwnedProgress{}, err
	}
	const readStratagems = `SELECT DISTINCT template_id FROM growth_instances
	 WHERE origin_server_id=? AND role_id=? AND server_id=? AND kind='stratagem' AND item_level>0 ORDER BY template_id`
	rows, err = executor.QueryContext(ctx, readStratagems, role.OriginServerID, role.RoleID, role.ServerID)
	if err != nil {
		return OwnedProgress{}, fmt.Errorf("read owned stratagem instances: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return OwnedProgress{}, err
		}
		raw, found := strings.CutPrefix(code, "stratagem_")
		id, err := strconv.Atoi(raw)
		if found && err == nil && id > 0 && strconv.Itoa(id) == raw {
			result.StratagemTypes = append(result.StratagemTypes, id)
		}
	}
	return result, rows.Err()
}
