package account

import (
	"time"

	"sanguo-server/internal/pkg/clock"
)

func (r *Rules) refreshStamina(now time.Time, state *State, balance int64) int64 {
	day := businessDay(now)
	if state.StaminaDay < day {
		state.StaminaDay, state.MealBits, state.StaminaBuys = day, 0, 0
	}
	capacity := r.staminaCap(state.Level, state.StaminaBonus)
	if balance >= capacity {
		state.StaminaAnchor = 0
		return 0
	}
	if state.StaminaAnchor == 0 {
		state.StaminaAnchor = now.UnixMicro()
		return 0
	}
	interval := time.Duration(r.pve.Stamina.RegenMinute) * time.Minute
	elapsed := now.Sub(time.UnixMicro(state.StaminaAnchor))
	if elapsed < interval {
		return 0
	}
	points := min(int64(elapsed/interval), capacity-balance)
	if balance+points >= capacity {
		state.StaminaAnchor = 0
	} else {
		state.StaminaAnchor += points * interval.Microseconds()
	}
	return points
}

func (r *Rules) updateStaminaAnchor(now time.Time, state *State, balance int64) {
	if balance >= r.staminaCap(state.Level, state.StaminaBonus) {
		state.StaminaAnchor = 0
	} else if state.StaminaAnchor == 0 {
		state.StaminaAnchor = now.UnixMicro()
	}
}

func (r *Rules) meal(now time.Time, state State, index int) (Meal, bool) {
	if index < 0 || index >= len(r.mealWindows) {
		return Meal{}, false
	}
	dayStart := clock.DayStart(now)
	window := r.mealWindows[index]
	meal := Meal{
		Index:    index + 1,
		StartsAt: dayStart.Add(window[0]).UTC(),
		EndsAt:   dayStart.Add(window[1]).UTC(),
		Quantity: r.pve.Stamina.MealBonus[index],
		Claimed:  state.MealBits&(1<<index) != 0,
	}
	meal.Available = state.StaminaDay == businessDay(now) && !meal.Claimed && !now.Before(meal.StartsAt) && now.Before(meal.EndsAt)
	return meal, true
}

func (r *Rules) tutorial(state State) Tutorial {
	checks := [...]struct{ done, available bool }{
		{state.TutorialFlags&trialDone != 0, true},
		{state.TutorialFlags&firstDrawDone != 0, true},
		{state.MainClears >= r.deployTarget, true},
		{state.TutorialFlags&guidedTenDone != 0, true},
		{state.TutorialFlags&terrainDone != 0, state.MainClears >= r.pve.Main.TutorialLoan.Stage-1},
		{state.MainClears >= r.homeTarget, true},
		{state.TutorialFlags&cityDone != 0, state.Level >= r.cityTarget},
	}
	for i, check := range checks {
		if !check.done {
			return Tutorial{Step: r.tutorials[i].ID, Available: check.available}
		}
	}
	return Tutorial{}
}

func (r *Rules) available(gate featureGate, state State, day int, eventOpen bool) bool {
	return state.Level >= gate.Level && state.MainClears >= max(gate.Stage, gate.Campaign) &&
		state.MainClears/r.pve.Main.StagesPerChapter >= gate.Chapter && day >= gate.day &&
		(!gate.RequireLegion || state.LegionID != 0) && (!gate.RequireEvent || eventOpen) &&
		(!gate.ShowOnce || !state.OfferShown)
}

func (r *Rules) status(now time.Time, state State, balance int64, imperialOpen bool) Status {
	day := openingDay(state.OpenedAt, now)
	out := Status{
		RoleCard: state.RoleCard, Experience: state.Experience, MainClears: state.MainClears,
		VIP: state.VIP, Stamina: balance, StaminaCap: r.staminaCap(state.Level, state.StaminaBonus),
		Tutorial: r.tutorial(state), StaminaBuys: state.StaminaBuys,
		OpeningOffer: r.available(r.features["opening_offer"], state, day, imperialOpen),
		Home:         make([]Building, 0, len(r.buildings)), Meals: make([]Meal, 0, len(r.mealWindows)),
	}
	if state.Level < len(r.thresholds) {
		out.NextLevelAt = r.thresholds[state.Level]
	}
	if state.VIP >= 0 && state.VIP < len(r.vipBuys) {
		out.PurchaseLimit = r.vipBuys[state.VIP]
	}
	out.NextBuyCost, _ = r.staminaPrice(state.StaminaBuys, state.VIP)
	if balance < out.StaminaCap && state.StaminaAnchor != 0 {
		next := time.UnixMicro(state.StaminaAnchor).Add(time.Duration(r.pve.Stamina.RegenMinute) * time.Minute).UTC()
		out.NextStamina = &next
	}
	for i := range r.mealWindows {
		meal, _ := r.meal(now, state, i)
		out.Meals = append(out.Meals, meal)
	}
	for _, building := range r.buildings {
		unlocked := state.Level >= building.Level && state.MainClears >= building.Stage
		destinations := make([]Destination, 0, len(building.Destinations))
		for _, id := range building.Destinations {
			destinations = append(destinations, Destination{id, unlocked && r.available(r.features[id], state, day, imperialOpen)})
		}
		out.Home = append(out.Home, Building{building.ID, building.Name, unlocked, destinations})
	}
	return out
}
