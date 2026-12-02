package battle

// Scenario holds authoritative encounter options. Public preview requests cannot set them.
type Scenario struct {
	Mechanic         string
	Ignite           bool
	DurationSeconds  int
	InfiniteDefender bool
	CarryHP          bool
	SupplyCutBoth    bool
	FreshAmbush      bool
	BanditEncounter  bool
	SupplyNode       bool
	Forest           bool
}

func (l *battleLoop) supplyCut(side int) bool {
	return l.scenario.SupplyCutBoth || l.req.SupplyCutSide != nil && *l.req.SupplyCutSide == side
}

func (l *battleLoop) banditEncounter() bool {
	return l.scenario.BanditEncounter || l.req.Terrain == "bandit"
}

func (l *battleLoop) supplyNode() bool {
	return l.scenario.SupplyNode || l.req.Terrain == "supply_node"
}

func (l *battleLoop) forest() bool {
	return l.scenario.Forest || l.req.Terrain == "forest"
}

func (l *battleLoop) openScenario() {
	scene, ticks := l.scenario.Mechanic, l.rules.Loop.Field.TickRateHz
	var upper, lower, ambush bool
	for _, u := range l.units {
		if u.cfg.Side != 0 || u.hp == 0 {
			continue
		}
		if u.cfg.Troop == TroopCav || u.cfg.Troop == TroopSpear {
			upper = upper || u.cfg.Row == 0
			lower = lower || u.cfg.Row == 2
		}
		if scene == "ambush" && (l.forest() || l.req.Terrain == "night") && u.cfg.Row != 1 {
			u.firstAmbushHit, ambush = true, true
		}
		if fraction := u.cfg.Modifiers["pve_maze_shield"]; l.scenario.CarryHP && fraction > 0 {
			l.fx.put(u, &effectInstance{key: "maze_relic_shield", source: u, until: l.fx.expiry(0),
				shield: roundAmount(u.cfg.Stats[StatHP] * fraction), label: "玄武护阵"})
		}
	}
	l.flank = upper && lower
	var leader *runtimeUnit
	for _, u := range l.units {
		if u.cfg.Side == 0 && u.hp > 0 && (leader == nil || u.cfg.IsCommander) {
			leader = u
		}
	}
	for _, u := range l.units {
		if u.cfg.Side != 1 || u.decoyOwner != nil {
			continue
		}
		l.frontColumn = max(u.cfg.Col, l.frontColumn)
		if scene == "flood" && u.cfg.Col < 2 {
			u.activeAt = 8 * ticks
		}
		if scene == "supply" && u.cfg.Row != 1 && (l.supply == nil || u.cfg.Col < l.supply.cfg.Col) {
			l.supply = u
		}
	}
	if ambush && leader != nil {
		for _, u := range l.units {
			if u.cfg.Side == 1 && u.cfg.Col == l.frontColumn && u.decoyOwner == nil {
				l.fx.applyStatus(leader, u, "S05", -1, 2*ticks, 0, "林地伏击")
			}
		}
	}
	if l.supply == nil && scene == "supply" {
		for _, u := range l.units {
			if u.cfg.Side == 1 && u.decoyOwner == nil && (l.supply == nil || u.cfg.Col < l.supply.cfg.Col) {
				l.supply = u
			}
		}
	}
	if scene == "boss_zhouyu" || l.scenario.CarryHP {
		for _, rule := range l.rules.scrolls[101].Rules {
			if rule.Effect == "ordinary_burn" {
				l.burnRatio = rule.Parameters["power"].Lv1
				l.burnTicks = int(rule.Parameters["duration"].Lv1)
				break
			}
		}
	}
}

// Authored stage mechanics are defined in campaign.json; rotation intervals are in pve_dungeons.json.
func (l *battleLoop) stepScenario() {
	ticks := l.rules.Loop.Field.TickRateHz
	scene := l.scenario.Mechanic
	if scene == "" || scene == "none" || ticks <= 0 || l.tick%ticks != 0 {
		return
	}
	second := l.tick / ticks
	switch scene {
	case "fire":
		if !l.scenario.Ignite || second > 10 {
			return
		}
		for _, a := range l.units {
			if a.cfg.Side != 0 || a.decoyOwner != nil {
				continue
			}
			for _, t := range l.units {
				if t.cfg.Side == 1 && t.cfg.Col >= l.frontColumn-1 && t.decoyOwner == nil && t.hp > 0 {
					l.applyDamage(a, t, roundAmount(l.fx.stats(t)[StatHP]*.02), "上风口火攻")
				}
			}
			break
		}
	case "siege":
		if second != 5 {
			return
		}
		for _, a := range l.units {
			if a.cfg.Side != 0 || a.hp <= 0 || a.cfg.Troop != TroopShield || a.cfg.Col < 2 {
				continue
			}
			for _, t := range l.units {
				if t.cfg.Side == 1 {
					for _, shield := range l.fx.state(t).active {
						shield.shield = 0
					}
					l.fx.emit(a, t, "tactic", "冲车破门")
				}
			}
			break
		}
	case "boss_dongzhuo":
		if second%15 == 0 {
			for _, t := range l.units {
				if t.cfg.Side == 0 && t.hp > 0 && t.decoyOwner == nil {
					if t.rage > 0 {
						t.rage = max(0, t.rage-150)
						l.recordRage(t)
					}
				}
			}
		}
	case "boss_zhouyu", "boss_lvbu":
		l.stepDamageTrial(scene, second)
	}
}

func (l *battleLoop) stepDamageTrial(scene string, second int) {
	if scene == "boss_zhouyu" && second%12 != 0 || scene == "boss_lvbu" && second%15 != 0 {
		return
	}
	for _, a := range l.units {
		if a.cfg.Side != 1 || a.hp <= 0 || a.decoyOwner != nil {
			continue
		}
		for _, t := range l.units {
			if t.cfg.Side != 0 || t.hp <= 0 || t.decoyOwner != nil {
				continue
			}
			if scene == "boss_zhouyu" {
				l.fx.applyStatus(a, t, "S09", -1, 0, l.fx.stats(a)[StatATK]*l.burnRatio, "永续业火")
			} else {
				l.effectStrike(a, t, 1, true, "狂暴横扫")
			}
		}
		break
	}
}

func (l *battleLoop) adjustScenario(u *runtimeUnit, panel *StatBlock) {
	if u.cfg.Side != 1 || l.scenario.Mechanic == "" || l.rules == nil {
		return
	}
	ticks := l.rules.Loop.Field.TickRateHz
	switch l.scenario.Mechanic {
	case "flank":
		if l.flank && u.cfg.Row == 1 && l.tick < 8*ticks {
			panel[StatDEF] *= .80
		}
	case "supply":
		if l.supply != nil && l.supply.hp <= 0 {
			panel[StatDEF] *= .65
		}
	case "boss_lvbu":
		if l.tick > l.deadline-15*ticks {
			panel[StatATK] *= 2
		}
	}
}
