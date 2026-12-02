package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/response"
)

type SavedTeams interface {
	ReadMatch(context.Context, string, int64, string) ([2]formation.Team, error)
}

type simulationRequest struct {
	battle.BattleRequest
	Source     string `json:"source"`
	DefenderID int64  `json:"defender_player_id"`
}

type simulationResult struct {
	battle.BattleReplay
	SceneType     string `json:"scene_type"`
	Source        string `json:"source"`
	ConfigVersion string `json:"config_version"`
}

func formationMode(scene string) (string, bool) {
	switch scene {
	case "", "pve", "pve_main", "pve_elite", "pve_daily", "pve_tower":
		return "pve", true
	case "arena":
		return "arena", true
	case "sheji", "sheji_city":
		return "sheji", true
	case "sandtable", "imperial":
		return scene, true
	}
	return "", false
}

func (s *Server) handleBattleSimulate(w http.ResponseWriter, r *http.Request) {
	var packet simulationRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	if err := decoder.Decode(&packet); err != nil {
		response.Fail(w, 400, 40001, "战斗请求格式无效")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		response.Fail(w, 400, 40001, "战斗请求包含多余数据")
		return
	}
	mode, ok := formationMode(packet.SceneType)
	if !ok {
		response.Fail(w, 400, 40002, "未知战斗场景")
		return
	}
	scene := packet.SceneType
	if scene == "" {
		scene = mode
	}
	req := battle.BattleRequest{Seed: packet.Seed, SceneType: scene}
	var teams [2]formation.Team
	var err error
	switch packet.Source {
	case "", "preview":
		packet.Source = "preview"
		teams, err = previewTeams(packet)
		if err != nil {
			response.Fail(w, 400, 40002, err.Error())
			return
		}
		req.Terrain, req.Weather, req.AmbushSide, req.SupplyCutSide = packet.Terrain, packet.Weather, packet.AmbushSide, packet.SupplyCutSide
	case "saved":
		if packet.DefenderID <= 0 || len(packet.Attackers) > 0 || len(packet.Defenders) > 0 || packet.Terrain != "" || packet.Weather != "" || packet.AmbushSide != nil || packet.SupplyCutSide != nil || packet.TacticBuffSide0 != 0 || packet.TacticBuffSide1 != 0 {
			response.Fail(w, 400, 40003, "存档演算只接受对方角色、场景和回放种子")
			return
		}
		scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 512 {
			response.Fail(w, 401, 40101, "需要有效游戏会话")
			return
		}
		if s.saved == nil {
			response.Fail(w, 503, 50301, "角色存档服务未就绪")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		teams, err = s.saved.ReadMatch(ctx, token, packet.DefenderID, mode)
		if errors.Is(err, formation.ErrSession) {
			response.Fail(w, 401, 40101, "游戏会话已失效")
			return
		}
		if errors.Is(err, formation.ErrNotFound) {
			response.Fail(w, 404, 40401, "未找到可用的场景编队")
			return
		}
		if err != nil {
			log.Printf("read battle formation: %v", err)
			response.Fail(w, 503, 50301, "角色存档读取失败")
			return
		}
		world := teams[0].World
		req.Terrain, req.Weather, req.AmbushSide, req.SupplyCutSide = world.Terrain, world.Weather, world.AmbushSide, world.SupplyCutSide
	default:
		response.Fail(w, 400, 40002, "未知战斗数据来源")
		return
	}
	catalog := s.store.Battle()
	for _, team := range teams {
		if team.ConfigVersion != "" && team.ConfigVersion != catalog.Version {
			response.Fail(w, http.StatusConflict, 40901, "战斗配置已更新，请重新进入")
			return
		}
	}
	if err = prepareMatch(&req, catalog, teams); err != nil {
		response.Fail(w, 422, 42201, err.Error())
		return
	}
	replay := battle.SimulateWithRules(req, catalog.Rules)
	response.OK(w, simulationResult{BattleReplay: replay, SceneType: req.SceneType, Source: packet.Source, ConfigVersion: catalog.Version})
}

func previewTeams(req simulationRequest) ([2]formation.Team, error) {
	var teams [2]formation.Team
	if req.DefenderID != 0 {
		return teams, fmt.Errorf("读取玩家编队请使用 saved 来源")
	}
	for side, rows := range [][]battle.SquadUnit{req.Attackers, req.Defenders} {
		if len(rows) < 1 || len(rows) > 6 {
			return teams, fmt.Errorf("每方须有一至六支武将方阵")
		}
		t := &teams[side]
		t.Formation.Side = side
		t.Carry = make(map[string]battle.CarryState)
		t.Account.Level = 1
		for _, u := range rows {
			if u.Row < 0 || u.Row >= 3 || u.Col < 0 || u.Col >= 4 {
				return teams, fmt.Errorf("阵位超出4列3路范围")
			}
			if u.Level < 0 || u.Level > 200 || u.UnitID == "" || len(u.UnitID) > 128 {
				return teams, fmt.Errorf("试算方阵ID或等级无效")
			}
			h := growth.Hero{UnitID: u.UnitID, GeneralID: u.GeneralID, Level: max(1, u.Level), Stars: 1, Slot: u.Row*4 + u.Col, PassiveLevel: max(1, u.PassiveLevel), UltimateLevel: max(1, u.UltLevel), StratagemID: u.StratagemID, StratagemLevel: u.StratagemLevel}
			if u.IsCommander {
				if t.Formation.CommanderGeneralID != 0 {
					return teams, fmt.Errorf("同侧只能指定一名主将")
				}
				t.Formation.CommanderGeneralID = u.GeneralID
			}
			if u.PassiveLevel < 0 || u.UltLevel < 0 {
				return teams, fmt.Errorf("技能等级无效")
			}
			if u.WeaponRank > 0 {
				h.WeaponForm = "exclusive"
				h.WeaponRank = u.WeaponRank
			}
			if u.WeaponRank < 0 {
				return teams, fmt.Errorf("神器等级无效")
			}
			if h.StratagemID != 0 && h.StratagemLevel == 0 {
				h.StratagemLevel = 1
			}
			if u.Carry != nil {
				t.Carry[h.UnitID] = *u.Carry
			}
			t.Account.Level = max(t.Account.Level, h.Level)
			t.Formation.Heroes = append(t.Formation.Heroes, h)
		}
	}
	return teams, nil
}

func prepareMatch(req *battle.BattleRequest, catalog gamedata.BattleTables, teams [2]formation.Team) error {
	if !slices.Contains([]string{"", "clear", "southeast_wind", "wind", "rain", "fog", "night"}, req.Weather) {
		return fmt.Errorf("未知战场天气")
	}
	if !slices.Contains([]string{"", "plain", "forest", "pass", "city", "depot", "river", "night", "fire", "water", "flood", "bandit", "supply_node", "gate"}, req.Terrain) {
		return fmt.Errorf("未知战场地形")
	}
	for _, side := range []*int{req.AmbushSide, req.SupplyCutSide} {
		if side != nil && (*side < 0 || *side > 1) {
			return fmt.Errorf("战术阵营无效")
		}
	}
	seen := make(map[string]bool)
	var buffers [2][6]battle.SquadUnit
	for side, t := range teams {
		units := t.Baked
		if len(units) == 0 {
			t.Formation.Side = side
			count, err := catalog.Baker.BakeInto(t.Account, t.Formation, &buffers[side])
			if err != nil {
				return fmt.Errorf("编队校验失败：%w", err)
			}
			units = buffers[side][:count]
		}
		if len(units) < 1 || len(units) > 6 {
			return fmt.Errorf("每方须有一至六支武将方阵")
		}
		for i := range units {
			u := &units[i]
			if u.UnitID == "" || seen[u.UnitID] {
				return fmt.Errorf("方阵实例ID重复或为空")
			}
			seen[u.UnitID] = true
			if err := catalog.Rules.ValidateSquad(*u); err != nil {
				return err
			}
			if carry, ok := t.Carry[u.UnitID]; ok {
				if req.SceneType != "sandtable" || carry.HP < 0 || float64(carry.HP) > u.Stats[battle.StatHP] || math.IsNaN(carry.Rage) || carry.Rage < 0 || carry.Rage > 1000 {
					return fmt.Errorf("继承兵力或怒气超出当前场景范围")
				}
				u.Carry = &carry
			}
		}
		if side == 0 {
			req.Attackers = units
		} else {
			req.Defenders = units
		}
	}
	return nil
}
