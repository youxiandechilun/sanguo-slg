package pve

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type mazeHealth struct {
	HP  int64 `json:"hp"`
	Max int64 `json:"max_hp"`
}

type mazeProgress struct {
	Week          int                `json:"week"`
	Floor         int                `json:"floor"`
	Power         int64              `json:"power_snapshot"`
	ConfigVersion string             `json:"snapshot_version,omitempty"`
	Selected      int                `json:"selected_node,omitempty"`
	Offer         string             `json:"merchant_offer,omitempty"`
	FreeUsed      int                `json:"weekly_free_revive_used"`
	PaidUsed      int                `json:"weekly_paid_revive_used"`
	Relics        []string           `json:"relics"`
	PendingRelics []string           `json:"pending_relics,omitempty"`
	Health        map[int]mazeHealth `json:"health,omitempty"`
}

type mazeChoice struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Power int64  `json:"power,omitempty"`
}

type BaguaMode struct {
	dep               Dependencies
	config            baguaRules
	encounters        specialEncounters
	bosses            map[int]baguaBoss
	rewards           map[int][]inventory.Delta
	nodes             map[string]baguaNode
	relics            map[string]baguaRelic
	offers            []baguaOffer
	offersByID        map[string]baguaOffer
	base, step, elite int64
}

func LoadBagua(dir string, dep Dependencies) (*BaguaMode, error) {
	cfg, err := loadBaguaConfig(dir)
	if err != nil {
		return nil, err
	}
	encounters, err := loadSpecialEncounters(dir)
	if err != nil {
		return nil, err
	}
	m := &BaguaMode{dep: dep, config: cfg, encounters: encounters, bosses: make(map[int]baguaBoss), rewards: make(map[int][]inventory.Delta),
		nodes: make(map[string]baguaNode), relics: make(map[string]baguaRelic), offersByID: make(map[string]baguaOffer),
		base: int64(math.Round(cfg.Power.Base * basisPoints)), step: int64(math.Round(cfg.Power.Step * basisPoints)), elite: int64(math.Round(cfg.Power.Elite * basisPoints))}
	for _, r := range cfg.Relics {
		m.relics[r.ID] = r
	}
	for _, n := range cfg.Nodes {
		m.nodes[n.ID] = n
	}
	for _, b := range cfg.Bosses {
		if b.Floor < 1 || b.Floor > cfg.Floors || m.bosses[b.Floor].Floor != 0 || encounters.templates[b.Encounter].ID == "" || !validSpecialRewards(b.Rewards) {
			return nil, fmt.Errorf("invalid bagua boss floor %d", b.Floor)
		}
		b.GeneralID = encounters.mazeBossGeneral(b.Name)
		if b.GeneralID == 0 {
			return nil, fmt.Errorf("unknown named bagua boss on floor %d", b.Floor)
		}
		m.bosses[b.Floor] = b
		m.rewards[b.Floor] = b.Rewards
	}
	if m.bosses[cfg.Floors].Floor == 0 || encounters.templates["vanguard"].ID == "" || encounters.templates["raid"].ID == "" {
		return nil, fmt.Errorf("missing bagua battle templates")
	}
	for key, rewards := range cfg.Rewards {
		var first, last int
		if _, err := fmt.Sscanf(key, "floors_%d_%d", &first, &last); err != nil || first < 1 || last < first || last > cfg.Floors || !validSpecialRewards(rewards) {
			return nil, fmt.Errorf("invalid bagua reward interval %q", key)
		}
		for floor := first; floor <= last; floor++ {
			if len(m.rewards[floor]) != 0 {
				return nil, fmt.Errorf("overlapping bagua floor reward %d", floor)
			}
			m.rewards[floor] = rewards
		}
	}
	if len(m.rewards) != cfg.Floors {
		return nil, fmt.Errorf("incomplete bagua floor rewards")
	}
	m.offers, err = loadBaguaOffers(dir, m.nodes["merchant"].Discount)
	if err != nil {
		return nil, err
	}
	for _, offer := range m.offers {
		if m.offersByID[offer.ID].ID != "" {
			return nil, fmt.Errorf("duplicate bagua merchant offer %q", offer.ID)
		}
		m.offersByID[offer.ID] = offer
	}
	return m, nil
}

func (*BaguaMode) ID() string                  { return baguaMode }
func (*BaguaMode) ReadOnly(action string) bool { return action == "status" }
func (m *BaguaMode) UnlockLevel() int          { return m.config.Level }

func (m *BaguaMode) SnapshotWeek(ctx context.Context, role model.Role, at time.Time) error {
	owner, ok := m.dep.State.(interface {
		Transact(context.Context, model.Role, func(context.Context) error) error
	})
	if !ok {
		return ErrInvalid
	}
	return owner.Transact(ctx, role, func(tx context.Context) error {
		state, err := m.dep.Accounts.Progress(tx, role)
		if err != nil {
			return err
		}
		player := Player{State: state, Now: at}
		if !specialUnlocked(player, m.config.Level, m.config.Day) {
			return nil
		}
		_, err = m.load(tx, player)
		return err
	})
}

func (m *BaguaMode) load(ctx context.Context, p Player) (mazeProgress, error) {
	week := routineDay(clock.WeekStart(p.Now))
	key := strconv.Itoa(week)
	state, found, err := LoadState[mazeProgress](ctx, m.dep.State, p.Role, m.ID(), key)
	if err != nil {
		return state, err
	}
	if found {
		if state.Week != week || state.Power <= 0 || state.Floor < 1 || state.Floor > m.config.Floors+1 {
			return mazeProgress{}, ErrConflict
		}
		return state, nil
	}
	team, err := m.dep.Teams.Capture(ctx, p.Role)
	if err != nil {
		return mazeProgress{}, err
	}
	if len(team.Units) == 0 || team.Power <= 0 {
		return mazeProgress{}, ErrLocked
	}
	state = mazeProgress{Week: week, Floor: 1, Power: team.Power, ConfigVersion: team.ConfigVersion, Relics: []string{}}
	if err := SaveState(ctx, m.dep.State, p.Role, m.ID(), key, state); err != nil {
		return mazeProgress{}, err
	}
	return state, nil
}

func (m *BaguaMode) Validate(ctx context.Context, p Player, c Command) error {
	if !specialUnlocked(p, m.config.Level, m.config.Day) {
		return ErrLocked
	}
	if c.Action == "status" {
		return nil
	}
	switch c.Action {
	case "choose", "challenge", "relic", "revive", "buy", "skip":
	default:
		return ErrInvalid
	}
	s, err := m.load(ctx, p)
	if err != nil {
		return err
	}
	if c.Stage > 0 && c.Stage != s.Floor {
		return ErrConflict
	}
	if c.Action == "relic" {
		if c.Choice < 1 || c.Choice > len(s.PendingRelics) {
			return ErrInvalid
		}
		return nil
	}
	if s.Floor > m.config.Floors || len(s.PendingRelics) > 0 {
		return ErrLocked
	}
	if c.Action == "revive" {
		if c.Key != "free" && c.Key != "paid" && c.Key != "" {
			return ErrInvalid
		}
		if c.Key == "paid" {
			if s.FreeUsed < m.config.FreeRevive || s.PaidUsed >= m.config.ExtraRevive {
				return ErrLocked
			}
		} else if s.FreeUsed >= m.config.FreeRevive {
			return ErrLocked
		}
		return nil
	}
	if c.Action == "buy" || c.Action == "skip" {
		if s.Selected == 0 || m.choiceAt(p, s, s.Selected).ID != "merchant" {
			return ErrConflict
		}
		if c.Action == "buy" && (s.Offer == "" || c.Key != s.Offer || m.offersByID[s.Offer].ID == "") {
			return ErrInvalid
		}
		return nil
	}
	choice, err := m.resolveChoice(p, s, c)
	if err != nil {
		return err
	}
	if choice.ID == "merchant" && s.Selected != 0 {
		return ErrConflict
	}
	if !isMazeBattle(choice.ID) && (c.Action == "challenge" || len(c.GeneralIDs) > 0) {
		return ErrInvalid
	}
	return nil
}

func (m *BaguaMode) resolveChoice(p Player, s mazeProgress, c Command) (mazeChoice, error) {
	index := c.Choice
	if index == 0 {
		if s.Selected != 0 {
			index = s.Selected
		} else if m.bosses[s.Floor].Floor != 0 {
			index = 1
		}
	}
	if s.Selected != 0 && s.Selected != index {
		return mazeChoice{}, ErrConflict
	}
	choice := m.choiceAt(p, s, index)
	if choice.ID == "" {
		return mazeChoice{}, ErrInvalid
	}
	return choice, nil
}

func (m *BaguaMode) choiceAt(p Player, s mazeProgress, index int) mazeChoice {
	choices := m.choices(p, s)
	if index < 1 || index > len(choices) {
		return mazeChoice{}
	}
	return choices[index-1]
}

func (m *BaguaMode) choices(p Player, s mazeProgress) []mazeChoice {
	if s.Floor > m.config.Floors {
		return []mazeChoice{}
	}
	if boss := m.bosses[s.Floor]; boss.Floor != 0 {
		return []mazeChoice{{Index: 1, ID: "boss", Name: boss.Name, Power: m.floorPower(s, false)}}
	}
	var available [4]baguaNode
	copy(available[:], m.config.Nodes)
	rng := mazeRandom(p.Role, s.Week, s.Floor, 1)
	choices := make([]mazeChoice, 0, m.config.Choices)
	for i := 0; i < m.config.Choices; i++ {
		total := 0
		for _, row := range available {
			total += row.Weight
		}
		roll := rng.IntN(total)
		for j, node := range available {
			roll -= node.Weight
			if roll >= 0 {
				continue
			}
			power := int64(0)
			if isMazeBattle(node.ID) {
				power = m.floorPower(s, node.ID == "elite")
			}
			choices = append(choices, mazeChoice{Index: i + 1, ID: node.ID, Name: node.Name, Power: power})
			available[j].Weight = 0
			break
		}
	}
	return choices
}

func isMazeBattle(id string) bool { return id == "guard" || id == "elite" || id == "boss" }

func (m *BaguaMode) floorPower(s mazeProgress, elite bool) int64 {
	base := m.base + m.step*int64(s.Floor-1)
	power := multiplySpecial(s.Power, base, true)
	if elite {
		power = multiplySpecial(power, basisPoints+m.elite, true)
	}
	return max(1, power)
}

func mazeRandom(role model.Role, week, floor int, salt uint64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(role.RoleID)^(uint64(role.OriginServerID)<<32), uint64(week)^uint64(floor)<<32^salt<<48))
}

func (m *BaguaMode) BuildEncounter(ctx context.Context, p Player, c Command) (*Encounter, error) {
	if c.Action != "choose" && c.Action != "challenge" {
		return nil, nil
	}
	s, err := m.load(ctx, p)
	if err != nil {
		return nil, err
	}
	choice, err := m.resolveChoice(p, s, c)
	if err != nil {
		return nil, err
	}
	if !isMazeBattle(choice.ID) {
		return nil, nil
	}
	var team Team
	if len(c.GeneralIDs) > 0 {
		team, err = m.dep.Teams.Reserves(ctx, p.Role, c.GeneralIDs)
	} else {
		team, err = m.dep.Teams.Capture(ctx, p.Role)
	}
	if err != nil {
		return nil, err
	}
	units, err := m.attackers(team, s, len(c.GeneralIDs) > 0)
	if err != nil {
		return nil, err
	}
	pattern, leader := "vanguard", 0
	if choice.ID == "elite" {
		pattern = "raid"
	}
	if choice.ID == "boss" {
		boss := m.bosses[s.Floor]
		pattern, leader = boss.Encounter, boss.GeneralID
	}
	defenders, err := m.encounters.npcs(pattern, 1, leader, choice.Power, 1, leader != 0)
	if err != nil {
		return nil, err
	}
	return &Encounter{Scene: m.ID(), Power: choice.Power, Defenders: defenders, Attackers: units, ConfigVersion: team.ConfigVersion}, nil
}
