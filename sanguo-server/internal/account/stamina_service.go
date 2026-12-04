package account

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type stateMutation func(context.Context, time.Time, *State, *int64) error

func assetRequest(operation, requestID string) string {
	digest := sha256.Sum256([]byte(operation + "\x00" + requestID))
	return "acct:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func validRequest(requestID string) bool {
	if requestID == "" || len(requestID) > 64 {
		return false
	}
	for i := 0; i < len(requestID); i++ {
		c := requestID[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_./:", rune(c))) {
			return false
		}
	}
	return true
}

func (s *Service) balanceAt(ctx context.Context, role model.Role, now time.Time, state *State) (int64, error) {
	balance, err := s.assets.Balance(ctx, role, inventory.Stamina)
	if err != nil {
		return 0, err
	}
	gain := s.rules.refreshStamina(now, state, balance)
	if gain == 0 {
		return balance, nil
	}
	id, err := s.ids.Next()
	if err != nil {
		return 0, err
	}
	err = s.assets.ApplyWithReason(ctx, role, assetRequest("regen", strconv.FormatInt(id, 10)), "account.stamina.regen", []inventory.Delta{{Asset: inventory.Stamina, Amount: gain}})
	return balance + gain, err
}

func (s *Service) Status(ctx context.Context, role model.Role) (Status, error) {
	state, balance, now, err := s.syncStamina(ctx, role)
	if err != nil {
		return Status{}, err
	}
	var imperialOpen bool
	if state.LegionID != 0 && s.imperial != nil {
		imperialOpen, err = s.imperial.IsOpen(ctx, role, now)
		if err != nil {
			return Status{}, err
		}
	}
	return s.rules.status(now, state, balance, imperialOpen), nil
}

// MealRedPoint counts meals that the current account snapshot can claim.
func (s *Service) MealRedPoint(_ context.Context, state State, now time.Time) (int, error) {
	if day := businessDay(now); state.StaminaDay < day {
		state.StaminaDay, state.MealBits = day, 0
	}
	count := 0
	for i := range s.rules.mealWindows {
		meal, _ := s.rules.meal(now, state, i)
		if meal.Available {
			count++
		}
	}
	return count, nil
}

// SyncStamina settles elapsed natural recovery before an external stamina grant.
// The caller keeps this and the grant in the same transaction.
func (s *Service) SyncStamina(ctx context.Context, role model.Role) error {
	_, _, _, err := s.syncStamina(ctx, role)
	return err
}

func (s *Service) syncStamina(ctx context.Context, role model.Role) (State, int64, time.Time, error) {
	var state State
	var balance int64
	var now time.Time
	err := s.repo.Within(ctx, func(tx context.Context) error {
		original, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		state = original
		now = s.now()
		balance, err = s.balanceAt(tx, role, now, &state)
		if err != nil {
			return err
		}
		if state == original {
			return nil
		}
		return s.repo.SaveState(tx, state)
	})
	return state, balance, now, err
}

func (s *Service) mutate(ctx context.Context, role model.Role, requestID, operation, input string, apply stateMutation) (MutationResult, error) {
	if !validRequest(requestID) {
		return MutationResult{}, ErrInvalid
	}
	fingerprint := sha256.Sum256([]byte(operation + "\x00" + input))
	var result MutationResult
	err := s.repo.Within(ctx, func(tx context.Context) error {
		original, err := s.repo.LockState(tx, role)
		if err != nil {
			return err
		}
		receipt, found, err := s.repo.Command(tx, role, requestID)
		if err != nil {
			return err
		}
		if found {
			if receipt.Fingerprint != fingerprint {
				return ErrRequestConflict
			}
			result = receipt.Result
			return nil
		}
		state := original
		now := s.now()
		balance, err := s.balanceAt(tx, role, now, &state)
		if err != nil {
			return err
		}
		if err := apply(tx, now, &state, &balance); err != nil {
			return err
		}
		s.rules.updateStaminaAnchor(now, &state, balance)
		if state != original {
			if err := s.repo.SaveState(tx, state); err != nil {
				return err
			}
			if err := s.recordTutorialTransition(tx, original, state, now); err != nil {
				return err
			}
		}
		if s.panels != nil && (state.Level != original.Level || state.MainClears != original.MainClears || state.VIP != original.VIP) {
			if err := s.panels.MarkGrowthDirty(tx, role); err != nil {
				return err
			}
		}
		if s.events != nil && (operation == "meal" || state.Level > original.Level || state.VIP > original.VIP) {
			event := model.GameEvent{ID: model.EventKey("account."+operation, requestID), At: now}
			if operation == "meal" {
				event.Progress = append(event.Progress, model.ProgressFact{Metric: "meal_claims", Amount: 1})
			}
			if state.Level > original.Level {
				event.Progress = append(event.Progress, model.ProgressFact{Metric: "account_level", Amount: int64(state.Level)})
				event.Contests = append(event.Contests, model.ContestFact{Metric: "account_level", Score: int64(state.Level), Absolute: true})
				event.Analytics.AccountLevel = state.Level
			}
			event.MeasureFormation = state.Level > original.Level || state.VIP > original.VIP
			if err := s.events.RecordGameEvent(tx, role, event); err != nil {
				return err
			}
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		result = MutationResult{Level: state.Level, Experience: state.Experience, MainClears: state.MainClears,
			Stamina: balance, StaminaBuys: state.StaminaBuys}
		return s.repo.PutCommand(tx, role, requestID, commandReceipt{ID: id, Fingerprint: fingerprint, Result: result})
	})
	if err != nil {
		return MutationResult{}, err
	}
	return result, nil
}

func (s *Service) ClaimMeal(ctx context.Context, role model.Role, requestID string, meal int) (MutationResult, error) {
	return s.mutate(ctx, role, requestID, "meal", strconv.Itoa(meal),
		func(tx context.Context, now time.Time, state *State, balance *int64) error {
			reward, valid := s.rules.meal(now, *state, meal-1)
			if !valid {
				return ErrInvalid
			}
			if !reward.Available {
				return ErrUnavailable
			}
			if err := s.assets.ApplyWithReason(tx, role, assetRequest("meal", requestID), "account.stamina.meal", []inventory.Delta{{Asset: inventory.Stamina, Amount: reward.Quantity}}); err != nil {
				return err
			}
			*balance += reward.Quantity
			state.MealBits |= 1 << (meal - 1)
			return nil
		})
}

func (s *Service) BuyStamina(ctx context.Context, role model.Role, requestID string) (MutationResult, error) {
	return s.buyStamina(ctx, role, requestID, nil)
}

func (s *Service) BuyStaminaAtPrice(ctx context.Context, role model.Role, requestID string, expectedGold int64) (MutationResult, error) {
	if expectedGold < 0 {
		return MutationResult{}, ErrInvalid
	}
	return s.buyStamina(ctx, role, requestID, &expectedGold)
}

func (s *Service) buyStamina(ctx context.Context, role model.Role, requestID string, expectedGold *int64) (MutationResult, error) {
	input := ""
	if expectedGold != nil {
		input = strconv.FormatInt(*expectedGold, 10)
	}
	return s.mutate(ctx, role, requestID, "buy", input,
		func(tx context.Context, _ time.Time, state *State, balance *int64) error {
			cost, permitted := s.rules.staminaPrice(state.StaminaBuys, state.VIP)
			if !permitted {
				return ErrUnavailable
			}
			if expectedGold != nil && cost != *expectedGold {
				return ErrStaminaQuote
			}
			amount := s.rules.pve.Stamina.BuyAmount
			deltas := []inventory.Delta{{Asset: inventory.Gold, Amount: -cost}, {Asset: inventory.Stamina, Amount: amount}}
			if err := s.assets.ApplyWithReason(tx, role, assetRequest("buy", requestID), "account.stamina.buy", deltas); err != nil {
				return err
			}
			*balance += amount
			state.StaminaBuys++
			return nil
		})
}

// UpdateVIP applies a level determined by the payment domain inside its transaction.
func (s *Service) UpdateVIP(ctx context.Context, role model.Role, requestID string, vip int) (MutationResult, error) {
	if vip < 0 || vip >= len(s.rules.vipBuys) {
		return MutationResult{}, ErrInvalid
	}
	return s.mutate(ctx, role, requestID, "vip", strconv.Itoa(vip),
		func(_ context.Context, _ time.Time, state *State, _ *int64) error {
			state.VIP = max(state.VIP, vip)
			return nil
		})
}

// SetStaminaBonus receives the academy's fully calculated bonus.
func (s *Service) SetStaminaBonus(ctx context.Context, role model.Role, requestID string, bonus int64) (MutationResult, error) {
	if bonus < 0 || bonus > math.MaxInt64-s.rules.pve.Stamina.MaxCap {
		return MutationResult{}, ErrInvalid
	}
	return s.mutate(ctx, role, requestID, "bonus", strconv.FormatInt(bonus, 10),
		func(_ context.Context, _ time.Time, state *State, _ *int64) error {
			state.StaminaBonus = bonus
			return nil
		})
}

func (s *Service) SettlePVE(ctx context.Context, role model.Role, requestID string, settlement PVESettlement) (MutationResult, error) {
	experience, err := s.rules.settlementExperience(settlement)
	if err != nil {
		return MutationResult{}, err
	}
	input := fmt.Sprintf("%s:%d:%d:%d", settlement.Mode, settlement.StaminaSpent, settlement.Experience, settlement.MainStage)
	return s.mutate(ctx, role, requestID, "pve", input,
		func(tx context.Context, _ time.Time, state *State, balance *int64) error {
			if settlement.Mode == MainFirst {
				if settlement.MainStage != state.MainClears+1 {
					return ErrUnavailable
				}
				state.MainClears = settlement.MainStage
			}
			if settlement.StaminaSpent != 0 {
				deltas := []inventory.Delta{{Asset: inventory.Stamina, Amount: -settlement.StaminaSpent}}
				if err := s.assets.ApplyWithReason(tx, role, assetRequest("pve", requestID), "account.pve."+string(settlement.Mode), deltas); err != nil {
					return err
				}
				*balance -= settlement.StaminaSpent
			}
			s.rules.addExperience(state, experience)
			return nil
		})
}

func (r *Rules) settlementExperience(settlement PVESettlement) (int64, error) {
	if settlement.StaminaSpent < 0 || settlement.Experience < 0 {
		return 0, ErrInvalid
	}
	var cost, expPerPoint int64
	switch settlement.Mode {
	case MainFirst:
		if settlement.MainStage <= 0 || settlement.MainStage > r.pve.Main.TotalStages || settlement.StaminaSpent != r.pve.Main.FirstStamina {
			return 0, ErrInvalid
		}
		return settlement.Experience, nil
	case Passive:
		if settlement.StaminaSpent != 0 || settlement.MainStage != 0 {
			return 0, ErrInvalid
		}
		return settlement.Experience, nil
	case MainRepeat:
		cost, expPerPoint = r.pve.Main.RepeatStamina, r.pve.Main.RepeatExperience
	case Elite:
		cost, expPerPoint = r.pve.Elite.Stamina, r.pve.Elite.Experience
	default:
		return 0, ErrInvalid
	}
	if settlement.MainStage != 0 || settlement.Experience != 0 || settlement.StaminaSpent == 0 ||
		settlement.StaminaSpent%cost != 0 || settlement.StaminaSpent > math.MaxInt64/expPerPoint {
		return 0, ErrInvalid
	}
	return settlement.StaminaSpent * expPerPoint, nil
}
