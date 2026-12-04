package growth

import (
	"strconv"
	"strings"

	"sanguo-server/internal/battle"
)

func loadGemEffects(config gemType, amounts []float64) ([]gemEffect, error) {
	if len(config.Columns) != len(amounts) {
		return nil, invalid("jade effects", config.ID)
	}
	effects := make([]gemEffect, 0, len(config.Columns))
	for i, column := range config.Columns {
		stat, ok := index[column.Stat]
		if !ok {
			return nil, invalid("jade stat", column.Stat)
		}
		effect := gemEffect{stat: battle.StatIndex(stat)}
		switch column.Unit {
		case "flat":
			effect.flat = amounts[i]
		case "bp":
			effect.flat = amounts[i] / 10000
		case "base_bp":
			effect.basisPoints = amounts[i]
		default:
			return nil, invalid("jade unit", column.Unit)
		}
		effects = append(effects, effect)
	}
	return effects, nil
}

func (g gem) addTo(panel *PanelAccumulator) {
	for _, effect := range g.Effects {
		panel.AddSpecial(effect.stat, effect.flat, effect.basisPoints)
	}
}

// GemLevel returns a level only for a hero jade template in the loaded catalog.
func (b *Baker) GemLevel(template string) int {
	if b == nil {
		return 0
	}
	if _, valid := b.gems[template]; !valid {
		return 0
	}
	suffix := strings.LastIndexByte(template, '_')
	if suffix < 0 {
		return 0
	}
	level, err := strconv.Atoi(template[suffix+1:])
	if err != nil || level <= 0 {
		return 0
	}
	return level
}
