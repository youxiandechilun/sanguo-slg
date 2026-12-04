package recruit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type AssetLedger interface {
	Apply(ctx context.Context, role model.Role, requestID string, deltas []inventory.Delta) error
	Balance(ctx context.Context, role model.Role, asset string) (int64, error)
	RecordGeneralGrants(ctx context.Context, role model.Role, requestID string, generalIDs []int) error
	RecordGeneralStars(ctx context.Context, role model.Role, requestID string, generalID, delta, balanceAfter int) error
}

type IDGenerator interface {
	Next() (int64, error)
}

type TutorialProgress interface {
	CheckRecruitTutorial(ctx context.Context, role model.Role, trigger string) error
	CompleteRecruitTutorial(ctx context.Context, role model.Role, trigger string) error
}

type PanelInvalidator interface {
	MarkGrowthDirty(context.Context, model.Role) error
}

type Service struct {
	rules    *Rules
	repo     Repo
	assets   AssetLedger
	ids      IDGenerator
	now      func() time.Time
	tutorial TutorialProgress
	entropy  func(int) (int, error)
	panels   PanelInvalidator
	events   model.EventRecorder
}

func NewService(rules *Rules, repo Repo, assets AssetLedger, ids IDGenerator, now func() time.Time, tutorial TutorialProgress) *Service {
	return &Service{rules: rules, repo: repo, assets: assets, ids: ids, now: now, tutorial: tutorial, entropy: randomIndex}
}

func (s *Service) WithPanelInvalidator(panels PanelInvalidator) *Service {
	s.panels = panels
	return s
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service { s.events = events; return s }

func randomIndex(size int) (int, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(int64(size)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

func (s *Service) Draw(ctx context.Context, role model.Role, req DrawRequest) (DrawReceipt, error) {
	if !validRequestID(req.RequestID, 64) {
		return DrawReceipt{}, ErrInvalid
	}
	payload := requestPayload{Operation: "draw", HallID: req.HallID, DrawCount: req.DrawCount, Payment: req.PaymentMethod, Tutorial: req.TutorialTrigger}
	hash, err := payloadHash(payload)
	if err != nil {
		return DrawReceipt{}, err
	}
	var result DrawReceipt
	err = s.repo.Transact(ctx, role, func(ctx context.Context, legacyRed int) error {
		existing, found, err := s.findReceipt(ctx, role, publicScope, req.RequestID, hash)
		if err != nil {
			return err
		}
		if found {
			if existing.Result.Draw == nil {
				return fmt.Errorf("draw receipt missing result")
			}
			result = *existing.Result.Draw
			return nil
		}
		h, tut, cost, err := s.rules.drawTerms(req)
		if err != nil {
			return err
		}
		receipt := Receipt{Scope: publicScope, RequestID: req.RequestID, Hash: hash, HallID: req.HallID, Tutorial: tut.Trigger, Result: receiptResult{Draw: &result}}
		if tut.Trigger != "" {
			prior, found, err := s.repo.FindTutorialReceipt(ctx, role, tut.HallID, tut.Trigger)
			if err != nil {
				return err
			}
			if found {
				if prior.Result.Draw == nil {
					return fmt.Errorf("tutorial receipt missing draw result")
				}
				result = *prior.Result.Draw
				receipt.Tutorial = ""
				return s.saveReceipt(ctx, role, receipt)
			}
			if err := s.checkTutorial(ctx, role, tut); err != nil {
				return err
			}
		}
		var pityHits [maxDrawCount]bool
		draw, err := s.drawNew(ctx, role, req, h, tut, cost, legacyRed, &pityHits)
		if err != nil {
			return err
		}
		result = draw
		receipt.Result.PityHits = pityHits[:len(draw.Results)]
		if s.events != nil {
			event := model.GameEvent{ID: model.EventKey("recruit.draw", req.RequestID), At: s.now()}
			if req.HallID == NormalHall {
				event.Progress = append(event.Progress, model.ProgressFact{Metric: "normal_draws", Amount: int64(len(draw.Results))})
			}
			if req.HallID == AdvancedHall {
				for _, card := range draw.Results {
					if card.Quality == "red" {
						event.Notice = &model.GameNotice{Kind: "recruit_red", Subject: strconv.FormatInt(role.RoleID, 10), Text: "高级招募收获常规红将", Entry: "advanced_recruit"}
						break
					}
				}
			}
			if len(event.Progress) != 0 || event.Notice != nil {
				if err := s.events.RecordGameEvent(ctx, role, event); err != nil {
					return err
				}
			}
		}
		return s.saveReceipt(ctx, role, receipt)
	})
	if err != nil {
		return DrawReceipt{}, err
	}
	return result, nil
}

func (s *Service) drawNew(ctx context.Context, role model.Role, req DrawRequest, h hall, tut tutorialRule, cost Cost, legacyRed int, pityHits *[maxDrawCount]bool) (DrawReceipt, error) {
	state, err := s.repo.LoadHall(ctx, role, req.HallID)
	if err != nil {
		return DrawReceipt{}, err
	}
	first := state.ID == 0
	if first {
		state.ID, err = s.ids.Next()
		if err != nil {
			return DrawReceipt{}, err
		}
		state.Pity = h.initialPity(legacyRed)
	}
	if req.PaymentMethod == PayCopper {
		if err := applyDailyCopper(&state, s.now().In(clock.Location()), req.DrawCount, h.CopperDailyLimit); err != nil {
			return DrawReceipt{}, err
		}
	}
	var cards [maxDrawCount]general
	var generalIDs [maxDrawCount]int
	for i := range cards[:req.DrawCount] {
		g, forced, err := s.drawGeneral(h, tut, i+1, state.Pity)
		if err != nil {
			return DrawReceipt{}, err
		}
		cards[i], generalIDs[i] = g, g.id
		pityHits[i] = forced
		advancePity(&state.Pity, h, g.quality)
	}
	owned, err := s.repo.FindOwned(ctx, role, generalIDs[:req.DrawCount])
	if err != nil {
		return DrawReceipt{}, err
	}
	result := DrawReceipt{RequestID: req.RequestID, HallID: req.HallID, TutorialTrigger: tut.Trigger, Cost: cost, Pity: state.Pity, Results: make([]DrawResult, 0, req.DrawCount)}
	var adds [maxDrawCount]OwnedGeneral
	newGenerals := adds[:0]
	var mutations [maxDrawCount + 1]inventory.Delta
	deltas := mutations[:0]
	if cost.Amount > 0 {
		deltas = append(deltas, inventory.Delta{Asset: cost.Asset, Amount: -cost.Amount})
	}
	for _, g := range cards[:req.DrawCount] {
		item := DrawResult{GeneralID: g.id, Quality: qualities[g.quality]}
		if found := owned[g.id]; found.InstanceID != 0 {
			item.Star, item.Shards = found.Star, s.rules.duplicate
			deltas = append(deltas, inventory.Delta{Asset: g.shard, Amount: item.Shards})
		} else {
			instance, err := s.newGeneral(g.id)
			if err != nil {
				return DrawReceipt{}, err
			}
			owned[g.id] = instance
			newGenerals = append(newGenerals, instance)
			item.New, item.Star = true, instance.Star
		}
		result.Results = append(result.Results, item)
	}
	ledgerID := ledgerRequestID(publicScope, req.RequestID, "draw", 0)
	if len(deltas) > 0 {
		if err := s.assets.Apply(ctx, role, ledgerID, deltas); err != nil {
			return DrawReceipt{}, err
		}
	}
	if err := s.insertGenerals(ctx, role, publicScope, req.RequestID, newGenerals); err != nil {
		return DrawReceipt{}, err
	}
	if err := s.repo.SaveHall(ctx, role, req.HallID, state, first); err != nil {
		return DrawReceipt{}, err
	}
	if tut.Trigger != "" {
		if err := s.tutorial.CompleteRecruitTutorial(ctx, role, tut.Trigger); err != nil {
			return DrawReceipt{}, err
		}
	}
	return result, nil
}

func (s *Service) checkTutorial(ctx context.Context, role model.Role, tut tutorialRule) error {
	if s.tutorial == nil {
		return ErrTutorial
	}
	if tut.Trigger == GuidedTen {
		_, found, err := s.repo.FindTutorialReceipt(ctx, role, tut.HallID, FirstSingle)
		if err != nil {
			return err
		}
		if !found {
			return ErrTutorial
		}
	}
	return s.tutorial.CheckRecruitTutorial(ctx, role, tut.Trigger)
}

func (s *Service) drawGeneral(h hall, tut tutorialRule, slot int, pity Pity) (general, bool, error) {
	if tut.Slot == slot {
		return s.rules.generals[tut.GeneralID], false, nil
	}
	roll, err := s.roll(weightTotal)
	if err != nil {
		return general{}, false, err
	}
	selected, forced := h.selectQuality(roll+1, pity)
	members := s.rules.pool[selected]
	index, err := s.roll(len(members))
	if err != nil {
		return general{}, false, err
	}
	return members[index], forced, nil
}

func (s *Service) roll(size int) (int, error) {
	index, err := s.entropy(size)
	if err != nil {
		return 0, fmt.Errorf("sample recruit result: %w", err)
	}
	if index < 0 || index >= size {
		return 0, fmt.Errorf("recruit random index %d outside pool of size %d", index, size)
	}
	return index, nil
}

func (s *Service) findReceipt(ctx context.Context, role model.Role, scope requestScope, key string, hash [32]byte) (Receipt, bool, error) {
	receipt, found, err := s.repo.FindReceipt(ctx, role, scope, key)
	if err == nil && found && receipt.Hash != hash {
		return Receipt{}, false, ErrConflict
	}
	return receipt, found, err
}

func (s *Service) saveReceipt(ctx context.Context, role model.Role, receipt Receipt) error {
	id, err := s.ids.Next()
	if err != nil {
		return err
	}
	receipt.ID = id
	return s.repo.SaveReceipt(ctx, role, receipt)
}

func payloadHash(payload requestPayload) ([32]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return [32]byte{}, fmt.Errorf("encode recruit request: %w", err)
	}
	return sha256.Sum256(data), nil
}

func ledgerRequestID(scope requestScope, requestID, kind string, generalID int) string {
	hash := sha256.Sum256([]byte(requestID))
	return "recruit:" + string(scope) + ":" + kind + ":" + strconv.Itoa(generalID) + ":" + hex.EncodeToString(hash[:])
}
