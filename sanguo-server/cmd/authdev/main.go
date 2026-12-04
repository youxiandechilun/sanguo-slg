package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

// 全业务零外依赖本地联调服（与正式 cmd/gameserver 100% 共享账号服务、HTTP 信封与 Bearer 鉴权协议）：
// 完整挂载：登录/注册/选服/热更新 + 主城状态/资产/红点 + 武将养成写库(growth.status/apply) + 实时聊天(liveops.chat) + 世界地图(sheji.cities)。
func main() {
	addr := os.Getenv("AUTHDEV_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18080"
	}
	configDir := os.Getenv("GAME_CONFIG_DIR")
	if configDir == "" {
		configDir = "configs"
	}
	rules, err := account.LoadRules(configDir)
	if err != nil {
		log.Fatalf("[authdev] load account rules: %v", err)
	}
	dataStore, err := gamedata.NewStore(configDir)
	if err != nil {
		log.Fatalf("[authdev] load gamedata configs: %v", err)
	}
	provider, err := account.NewSignedIdentityProvider([]byte("sanguo-local-dev-signing-key-32-bytes-minimum"), clock.Now)
	if err != nil {
		log.Fatalf("[authdev] init signing key: %v", err)
	}

	opened := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo := account.NewMemoryRepo([]account.Server{
		{ID: 1, Name: "S1 官渡争雄", Status: account.ServerRecommended, OpenedAt: opened},
		{ID: 2, Name: "S2 赤壁烽火", Status: account.ServerRecommended, OpenedAt: opened},
		{ID: 3, Name: "S3 虎牢扬威", Status: account.ServerRecommended, OpenedAt: opened},
		{ID: 4, Name: "S4 夷陵星火", Status: account.ServerRecommended, OpenedAt: opened},
		{ID: 5, Name: "S5 襄樊铁壁", Status: account.ServerOpen, OpenedAt: opened},
		{ID: 6, Name: "S6 汉中定鼎", Status: account.ServerOpen, OpenedAt: opened},
		{ID: 7, Name: "S7 街亭奇谋", Status: account.ServerOpen, OpenedAt: opened},
		{ID: 8, Name: "S8 濡须听潮", Status: account.ServerOpen, OpenedAt: opened},
		{ID: 9, Name: "S9 白帝托孤", Status: account.ServerOpen, OpenedAt: opened},
		{ID: 10, Name: "S10 定军斩将", Status: account.ServerMaintenance, OpenedAt: opened},
		{ID: 11, Name: "S11 长坂七进", Status: account.ServerRecommended, OpenedAt: opened},
		{ID: 12, Name: "S12 合肥破阵", Status: account.ServerOpen, OpenedAt: opened},
	})
	svc := account.NewService(repo, repo, provider, &seqID{next: 10000}, clock.Now, rules).
		WithPasswordAuth(account.NewMemoryPasswordStore(), provider)

	if res, err := svc.RegisterPassword(context.Background(), "sanguo01", "123456"); err == nil {
		_, _ = svc.CreateRole(context.Background(), res.Credential, 1, "汉室主公", "seed-role-s1")
	}

	hub := newDevGameplayHub(dataStore)
	authWrap := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, ok := gamehttp.Bearer(r.Header.Get("Authorization"))
			if !ok {
				response.Fail(w, http.StatusUnauthorized, 40101, "需要有效游戏会话")
				return
			}
			role, err := svc.Authenticate(r.Context(), token)
			if err != nil {
				response.Fail(w, http.StatusUnauthorized, 40101, "需要有效游戏会话")
				return
			}
			next(w, r.WithContext(gamehttp.WithRole(r.Context(), role)))
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		response.OK(w, map[string]any{"ready": true, "mode": "authdev-full"})
	})
	account.NewHandler(svc).Register(mux, authWrap)
	hub.Register(mux, authWrap)

	log.Printf("[authdev] full gameplay dev server listening on http://%s (demo: sanguo01 / 123456)", addr)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[authdev] server error: %v", err)
	}
}

type seqID struct{ next int64 }

func (s *seqID) Next() (int64, error) { return atomic.AddInt64(&s.next, 1), nil }

// -------------------- 内存全业务中枢（资产 / 武将养成写库 / 实时聊天 / 世界地图城池） --------------------

type devHeroProgress struct {
	GeneralID       int    `json:"general_id"`
	Level           int    `json:"level"`
	PotentialLevel  int    `json:"potential_level"`
	DivineRank      int    `json:"divine_rank"`
	Cultivation     int    `json:"cultivation"`
	PassiveLevel    int    `json:"passive_level"`
	UltimateLevel   int    `json:"ultimate_level"`
	WeaponLevel     int    `json:"weapon_level"`
	SealRank        int    `json:"seal_rank"`
	SealKind        string `json:"seal_kind"`
	GearEnhance     [4]int `json:"gear_enhance"`
	GearRefine      [4]int `json:"gear_refine"`
	GemAverageLevel int    `json:"gem_average_level"`
	GemStream       string `json:"gem_stream"`
	StarLevel       int    `json:"star_level"`
	StratagemID     int    `json:"stratagem_id"`
	StratagemName   string `json:"stratagem_name"`
}

type devRoleBag struct {
	Version int64
	Assets  map[string]int64
	Heroes  map[int]*devHeroProgress
}

type devChatMsg struct {
	ID      int64  `json:"message_id,string"`
	Channel string `json:"channel"`
	Sender  string `json:"sender"`
	Nation  string `json:"nation"`
	VIP     int    `json:"vip_level"`
	Time    string `json:"time"`
	Text    string `json:"text"`
}

type devGameplayHub struct {
	mu       sync.Mutex
	store    *gamedata.Store
	roles    map[int64]*devRoleBag
	chats    map[string][]devChatMsg
	nextChat int64
}

func newDevGameplayHub(store *gamedata.Store) *devGameplayHub {
	h := &devGameplayHub{
		store:    store,
		roles:    make(map[int64]*devRoleBag),
		chats:    make(map[string][]devChatMsg),
		nextChat: 1000,
	}
	h.chats["world"] = []devChatMsg{
		{ID: 1, Channel: "world", Sender: "蜀汉军师", Nation: "蜀", VIP: 6, Time: "21:30", Text: "官渡前线集结完毕，请各路诸侯支援洛阳渡口！"},
		{ID: 2, Channel: "world", Sender: "虎痴许褚", Nation: "魏", VIP: 4, Time: "21:35", Text: "刚把自带战装拉到 19 阶流光外观，战力直接暴涨！"},
	}
	h.chats["system"] = []devChatMsg{
		{ID: 3, Channel: "system", Sender: "九州军报", Nation: "汉", VIP: 0, Time: "21:00", Text: "欢迎进入三国霸业联机服，全武将 36 阶外观演进与跨将自由锦囊已开启。"},
	}
	h.chats["legion"] = []devChatMsg{
		{ID: 4, Channel: "legion", Sender: "江东都督", Nation: "吴", VIP: 8, Time: "21:40", Text: "今晚 20:00 军团合围赤壁水寨，请各位主公提前配好先声夺人锦囊！"},
	}
	h.chats["friends"] = []devChatMsg{
		{ID: 5, Channel: "friends", Sender: "常山赵子龙", Nation: "蜀", VIP: 5, Time: "21:42", Text: "主公，今日演武场切磋一波？"},
	}
	return h
}

func (h *devGameplayHub) ensureBagLocked(roleID int64) *devRoleBag {
	bag, ok := h.roles[roleID]
	if !ok {
		bag = &devRoleBag{
			Version: 1,
			Assets: map[string]int64{
				"copper":        248000000,
				"jade":          315000,
				"hero_exp_book": 95000,
				"gear_stone":    82000,
			},
			Heroes: make(map[int]*devHeroProgress),
		}
		h.roles[roleID] = bag
	}
	return bag
}

func (h *devGameplayHub) ensureHeroLocked(bag *devRoleBag, gid int) *devHeroProgress {
	hp, ok := bag.Heroes[gid]
	if !ok {
		hp = &devHeroProgress{
			GeneralID:       gid,
			Level:           100,
			PotentialLevel:  12,
			DivineRank:      4,
			Cultivation:     4,
			PassiveLevel:    8,
			UltimateLevel:   8,
			WeaponLevel:     3,
			SealRank:        175,
			SealKind:        "tiger",
			GearEnhance:     [4]int{178, 175, 175, 174},
			GearRefine:      [4]int{120, 115, 115, 110},
			GemAverageLevel: 176,
			GemStream:       "赤玉-主攻",
			StarLevel:       4,
			StratagemID:     101,
			StratagemName:   "先声夺人",
		}
		bag.Heroes[gid] = hp
	}
	return hp
}

func (h *devGameplayHub) Register(mux *http.ServeMux, auth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/inventory.list", auth(h.handleInventoryList))
	mux.HandleFunc("POST /api/game/v1/liveops.redpoints.status", auth(h.handleRedPoints))
	mux.HandleFunc("POST /api/game/v1/growth.status", auth(h.handleGrowthStatus))
	mux.HandleFunc("POST /api/game/v1/growth.apply", auth(h.handleGrowthApply))
	mux.HandleFunc("POST /api/game/v1/liveops.chat", auth(h.handleChat))
	mux.HandleFunc("POST /api/game/v1/sheji.cities", h.handleShejiCities)
}

func (h *devGameplayHub) handleInventoryList(w http.ResponseWriter, r *http.Request) {
	role, _ := gamehttp.Role(r.Context())
	h.mu.Lock()
	bag := h.ensureBagLocked(role.RoleID)
	items := make([]map[string]any, 0, len(bag.Assets))
	for k, v := range bag.Assets {
		items = append(items, map[string]any{"item_id": k, "quantity": v})
	}
	h.mu.Unlock()
	response.OK(w, map[string]any{"items": items, "overflow": []any{}})
}

func (h *devGameplayHub) handleRedPoints(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, map[string]any{
		"redpoints": map[string]int{
			"growth.hero":   1,
			"daily.tasks":   2,
			"social.mail":   1,
			"social.legion": 1,
		},
	})
}

func (h *devGameplayHub) handleGrowthStatus(w http.ResponseWriter, r *http.Request) {
	role, _ := gamehttp.Role(r.Context())
	var req struct {
		GeneralID int `json:"general_id"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	h.mu.Lock()
	bag := h.ensureBagLocked(role.RoleID)
	heroes := make([]*devHeroProgress, 0, len(bag.Heroes))
	if req.GeneralID > 0 {
		if hp, exists := bag.Heroes[req.GeneralID]; exists {
			heroes = append(heroes, hp)
		}
	} else {
		for _, hp := range bag.Heroes {
			heroes = append(heroes, hp)
		}
	}
	ver := bag.Version
	copper := bag.Assets["copper"]
	jade := bag.Assets["jade"]
	h.mu.Unlock()
	response.OK(w, map[string]any{
		"version": ver,
		"copper":  copper,
		"jade":    jade,
		"heroes":  heroes,
	})
}

func (h *devGameplayHub) handleGrowthApply(w http.ResponseWriter, r *http.Request) {
	role, _ := gamehttp.Role(r.Context())
	var req struct {
		RequestID  string `json:"request_id"`
		Action     string `json:"action"`
		GeneralID  int    `json:"general_id"`
		Slot       int    `json:"slot"`
		Count      int    `json:"count"`
		Key        string `json:"key"`
		CopperCost int64  `json:"copper_cost"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	if req.GeneralID <= 0 || req.Action == "" {
		response.Fail(w, http.StatusBadRequest, 1101, "无效的养成指令")
		return
	}
	if req.Count <= 0 {
		req.Count = 1
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	bag := h.ensureBagLocked(role.RoleID)
	hp := h.ensureHeroLocked(bag, req.GeneralID)

	switch req.Action {
	case "hero_level_up":
		hp.Level = min(200, hp.Level+req.Count)
	case "hero_potential":
		hp.PotentialLevel = min(20, hp.PotentialLevel+req.Count)
	case "hero_divine":
		hp.DivineRank = min(18, hp.DivineRank+req.Count)
	case "hero_awaken":
		hp.Cultivation = min(15, hp.Cultivation+req.Count)
	case "hero_star_up":
		hp.StarLevel = min(5, hp.StarLevel+1)
	case "hero_skill_passive":
		hp.PassiveLevel = min(15, hp.PassiveLevel+req.Count)
	case "hero_skill_ult":
		hp.UltimateLevel = min(15, hp.UltimateLevel+req.Count)
	case "hero_skill_onekey":
		hp.PassiveLevel = min(15, hp.PassiveLevel+1)
		hp.UltimateLevel = min(15, hp.UltimateLevel+1)
	case "gear_enhance":
		idx := max(0, min(3, req.Slot))
		hp.GearEnhance[idx] = min(360, hp.GearEnhance[idx]+req.Count)
	case "gear_refine":
		idx := max(0, min(3, req.Slot))
		hp.GearRefine[idx] = min(360, hp.GearRefine[idx]+req.Count)
	case "gem_upgrade":
		hp.GemAverageLevel = min(360, hp.GemAverageLevel+req.Count)
		if req.Key != "" {
			hp.GemStream = req.Key
		}
	case "weapon_upgrade":
		hp.WeaponLevel = min(360, hp.WeaponLevel+req.Count)
	case "seal_upgrade":
		hp.SealRank = min(360, hp.SealRank+req.Count)
		if req.Key != "" {
			hp.SealKind = req.Key
		}
	case "stratagem_equip":
		hp.StratagemID = req.Slot
		hp.StratagemName = req.Key
	case "stratagem_unequip":
		hp.StratagemID = 0
		hp.StratagemName = "未装配"
	case "hero_rebirth":
		hp.Level = 1
		hp.PotentialLevel = 0
		hp.DivineRank = 0
		hp.Cultivation = 0
		hp.PassiveLevel = 1
		hp.UltimateLevel = 1
		hp.WeaponLevel = 0
		hp.SealRank = 1
		hp.GearEnhance = [4]int{0, 0, 0, 0}
		hp.GearRefine = [4]int{0, 0, 0, 0}
		hp.GemAverageLevel = 1
		hp.StratagemID = 0
		hp.StratagemName = "未装配"
	default:
		response.Fail(w, http.StatusBadRequest, 1101, "未知养成操作: "+req.Action)
		return
	}

	if req.CopperCost > 0 && bag.Assets["copper"] >= req.CopperCost {
		bag.Assets["copper"] -= req.CopperCost
	}
	bag.Version++

	response.OK(w, map[string]any{
		"version": bag.Version,
		"action":  req.Action,
		"hero":    hp,
		"copper":  bag.Assets["copper"],
		"jade":    bag.Assets["jade"],
	})
}

func (h *devGameplayHub) handleChat(w http.ResponseWriter, r *http.Request) {
	role, _ := gamehttp.Role(r.Context())
	var req struct {
		Action    string `json:"action"`
		RequestID string `json:"request_id"`
		Channel   string `json:"channel"`
		Text      string `json:"text"`
		Sender    string `json:"sender"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	ch := strings.ToLower(strings.TrimSpace(req.Channel))
	if ch == "" {
		ch = "world"
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	switch strings.ToLower(req.Action) {
	case "send":
		body := strings.TrimSpace(req.Text)
		if body == "" {
			response.Fail(w, http.StatusBadRequest, 46001, "聊天内容不能为空")
			return
		}
		sender := strings.TrimSpace(req.Sender)
		if sender == "" {
			sender = "汉室主公"
		}
		h.nextChat++
		msg := devChatMsg{
			ID:      h.nextChat,
			Channel: ch,
			Sender:  sender,
			Nation:  "汉",
			VIP:     5,
			Time:    clock.Now().Format("15:04"),
			Text:    body,
		}
		h.chats[ch] = append(h.chats[ch], msg)
		if len(h.chats[ch]) > 60 {
			h.chats[ch] = h.chats[ch][len(h.chats[ch])-60:]
		}
		_ = role
		response.OK(w, map[string]any{"status": "sent", "message": msg})
	default:
		list := h.chats[ch]
		out := make([]devChatMsg, len(list))
		copy(out, list)
		response.OK(w, map[string]any{"status": "ok", "messages": out})
	}
}

func (h *devGameplayHub) handleShejiCities(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, map[string]any{
		"server_id":        1,
		"max_city_per_uid": 1,
		"shield_minutes":   30,
		"fatigue_hours":    4,
		"tiers":            h.store.Cities(),
		"live_cities": []map[string]any{
			{"city_id": 101, "name": "洛阳", "tier": "emperor", "owner_faction": "wei", "garrison": 185000, "shielded": false},
			{"city_id": 102, "name": "长安", "tier": "king", "owner_faction": "shu", "garrison": 142000, "shielded": false},
			{"city_id": 103, "name": "许昌", "tier": "prefecture", "owner_faction": "wei", "garrison": 128000, "shielded": true},
			{"city_id": 104, "name": "建业", "tier": "prefecture", "owner_faction": "wu", "garrison": 119000, "shielded": false},
			{"city_id": 105, "name": "成都", "tier": "prefecture", "owner_faction": "shu", "garrison": 121000, "shielded": false},
			{"city_id": 106, "name": "襄阳", "tier": "county", "owner_faction": "qun", "garrison": 86000, "shielded": false},
		},
	})
}

var _ = model.Role{}
