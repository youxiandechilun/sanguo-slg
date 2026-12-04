package growth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type OperationPlanner interface {
	Plan(*OperationState, OperationRequest) (OperationPlan, error)
}

type Service struct {
	rules      OperationPlanner
	repo       OperationRepo
	assets     GrowthLedger
	ids        GrowthIDGenerator
	dirty      GrowthInvalidator
	now        func() time.Time
	staminaCap func(context.Context, model.Role, string, int64) error
	events     model.EventRecorder
}

func NewService(rules OperationPlanner, repo OperationRepo, assets GrowthLedger, ids GrowthIDGenerator, dirty GrowthInvalidator, now func() time.Time) *Service {
	return &Service{rules: rules, repo: repo, assets: assets, ids: ids, dirty: dirty, now: now}
}

func (s *Service) WithStaminaCap(update func(context.Context, model.Role, string, int64) error) *Service {
	s.staminaCap = update
	return s
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service { s.events = events; return s }

func (s *Service) Status(ctx context.Context, role model.Role, generalID int, instanceID string) (GrowthStatus, error) {
	var result GrowthStatus
	err := s.repo.Transact(ctx, role, func(ctx context.Context, owner roleState) error {
		meta, state, err := s.load(ctx, role, owner, OperationRequest{GeneralID: generalID, InstanceID: instanceID})
		if err != nil {
			return err
		}
		result = GrowthStatus{Version: meta.Version, State: state}
		return nil
	})
	return result, err
}

func (s *Service) ListItems(ctx context.Context, role model.Role, afterID int64) (GrowthItemPage, error) {
	var page GrowthItemPage
	if afterID < 0 {
		return page, ErrOperationInvalid
	}
	err := s.repo.Transact(ctx, role, func(ctx context.Context, _ roleState) error {
		var err error
		page, err = s.repo.ListBag(ctx, role, afterID, 30)
		return err
	})
	return page, err
}

func (s *Service) PreviewRebirth(ctx context.Context, role model.Role, generalID int) (RebirthPreview, error) {
	var result RebirthPreview
	if generalID <= 0 {
		return result, ErrOperationInvalid
	}
	err := s.repo.Transact(ctx, role, func(ctx context.Context, owner roleState) error {
		meta, state, err := s.load(ctx, role, owner, OperationRequest{GeneralID: generalID})
		if err != nil {
			return err
		}
		refunds, err := s.repo.Refundable(ctx, role, generalID)
		if err != nil {
			return err
		}
		if err := verifyGrowthRefund(state.refundableState(*state.Hero), meta.RefundCoverage[generalID], refunds); err != nil {
			return err
		}
		if refunds == nil {
			refunds = []inventory.Delta{}
		}
		result = RebirthPreview{Version: meta.Version, GeneralID: generalID, Refunds: refunds, Detached: detachHero(&state)}
		return nil
	})
	return result, err
}

func (s *Service) Execute(ctx context.Context, role model.Role, req OperationRequest) (OperationResult, error) {
	if err := validateOperationRequest(req); err != nil {
		return OperationResult{}, err
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return OperationResult{}, fmt.Errorf("encode growth request: %w", err)
	}
	hash := sha256.Sum256(payload)
	var result OperationResult
	err = s.repo.Transact(ctx, role, func(ctx context.Context, owner roleState) error {
		prior, found, err := s.repo.FindReceipt(ctx, role, req.RequestID)
		if err != nil {
			return err
		}
		if found {
			if prior.Hash != hash {
				return ErrOperationConflict
			}
			result = prior.Result
			return nil
		}
		meta, state, err := s.load(ctx, role, owner, req)
		if err != nil {
			return err
		}
		if meta.Version != req.ExpectedVersion {
			return ErrGrowthVersion
		}
		loaded := make(map[string]bool, len(state.Items))
		for id := range state.Items {
			loaded[id] = true
		}
		result, err = s.settle(ctx, role, req, hash, meta, &state, loaded)
		return err
	})
	if err != nil {
		return OperationResult{}, err
	}
	return result, nil
}

func (s *Service) load(ctx context.Context, role model.Role, owner roleState, req OperationRequest) (growthMeta, OperationState, error) {
	var state OperationState
	meta, err := s.repo.LoadMeta(ctx, role)
	if err != nil {
		return meta, state, err
	}
	state.Account = owner.Account
	state.Now = s.now()
	now := clock.DayStart(state.Now)
	open := clock.DayStart(owner.OpenedAt)
	state.Account.ServerDay = max(1, int(now.Sub(open)/(24*time.Hour))+1)
	state.Hero, state.TargetHero, err = s.repo.LoadHeroes(ctx, role, req.GeneralID, req.TargetGeneralID)
	if err != nil {
		return meta, state, err
	}
	if req.GeneralID != 0 && state.Hero == nil || req.TargetGeneralID != 0 && state.TargetHero == nil {
		return meta, state, ErrGrowthOwner
	}
	if req.ModuleID == 21 || req.ModuleID == 22 || req.ModuleID == 27 || req.ModuleID == 30 {
		if err := s.repo.LoadCollection(ctx, role, &state.Account); err != nil {
			return meta, state, err
		}
	}
	state.Items, err = s.repo.LoadItems(ctx, role, req)
	if err != nil {
		return meta, state, err
	}
	state.Items = growMap(state.Items)
	state.Ranks = growMap(meta.Ranks)
	state.Numbers = growMap(meta.Numbers)
	state.PendingAffixes = growMap(meta.PendingAffixes)
	state.AcademyProjects = growMap(meta.AcademyProjects)
	state.Residence = meta.Residence
	if state.Residence != nil {
		state.Residence.refresh(state.Now)
	}
	if (req.ModuleID == 30 || req.ModuleID == 24) && len(req.Ingredients) > 0 || req.ModuleID == 20 && req.Action == "visit" {
		bag, err := s.assets.List(ctx, role, 0)
		if err != nil {
			return meta, state, err
		}
		state.Balances = make(map[string]int64, len(bag.Balances))
		for _, b := range bag.Balances {
			state.Balances[b.Asset] = b.Amount
		}
	}
	state.Roll = operationRoll
	return meta, state, nil
}

func growMap[K comparable, V any](items map[K]V) map[K]V {
	if items == nil {
		return make(map[K]V)
	}
	return items
}

func (s *Service) settle(ctx context.Context, role model.Role, req OperationRequest, hash [32]byte, meta growthMeta, state *OperationState, loaded map[string]bool) (OperationResult, error) {
	result := OperationResult{RequestID: req.RequestID, Version: meta.Version}
	if meta.Version == math.MaxInt64 {
		return result, ErrOperationConflict
	}
	id, err := s.ids.Next()
	if err != nil {
		return result, err
	}
	oldStars := 0
	var beforeRefund refundableFingerprint
	var coverageBefore refundCoverage
	var startedWithoutRefunds bool
	priorFacts := measureBeforeGrowth(state, req)
	if state.Hero != nil {
		oldStars = state.Hero.Stars
		beforeRefund = state.refundableState(*state.Hero)
		startedWithoutRefunds = !beforeRefund.hasSpend()
		coverageBefore = meta.RefundCoverage[state.Hero.GeneralID]
	}
	var plan OperationPlan
	switch req.Action {
	case "rebirth":
		plan.Costs, err = s.repo.Refundable(ctx, role, req.GeneralID)
		if err != nil {
			return result, err
		}
		if err := verifyGrowthRefund(beforeRefund, coverageBefore, plan.Costs); err != nil {
			return result, err
		}
		result.Detached = detachHero(state)
		state.moveWashState(req.GeneralID, 0)
		if err := s.repo.CloseSpends(ctx, role, req.GeneralID, id); err != nil {
			return result, err
		}
		delete(meta.RefundCoverage, req.GeneralID)
	case "inherit":
		if err := s.prepareInheritance(ctx, role, meta, state, beforeRefund); err != nil {
			return result, err
		}
		state.moveWashState(req.GeneralID, req.TargetGeneralID)
		if err := s.repo.TransferSpends(ctx, role, req.GeneralID, req.TargetGeneralID); err != nil {
			return result, err
		}
		delete(meta.RefundCoverage, req.GeneralID)
		delete(meta.RefundCoverage, req.TargetGeneralID)
		if coverageBefore.Fingerprint != "" && coverageBefore.Fingerprint == beforeRefund.signature() {
			meta.RefundCoverage = growMap(meta.RefundCoverage)
			meta.RefundCoverage[req.TargetGeneralID] = coverageBefore
		}
	default:
		instanceID, nextErr := s.ids.Next()
		if nextErr != nil {
			return result, nextErr
		}
		state.NewInstanceID = strconv.FormatInt(instanceID, 10)
		plan, err = s.rules.Plan(state, req)
		if err != nil {
			return result, err
		}
	}
	result.Hero, result.TargetHero, result.Account = state.Hero, state.TargetHero, &state.Account
	if req.ModuleID == 20 {
		result.Residence = state.Residence
	}
	result.Quote, result.Changes = plan.Quote, plan.Costs
	if plan.Inspect {
		return result, nil
	}
	// Changing a jade type preserves its level and already verified spending.
	if req.ModuleID == 10 && req.Action == "switch" && !beforeRefund.UnverifiedWash &&
		coverageBefore.Fingerprint != "" && coverageBefore.Fingerprint == beforeRefund.signature() {
		coverageBefore.Fingerprint = state.refundableState(*state.Hero).signature()
		meta.RefundCoverage[req.GeneralID] = coverageBefore
	}
	if len(plan.Costs) > 0 {
		if err := s.assets.ApplyWithReason(ctx, role, growthRequestID(req.RequestID, "assets"), "growth."+req.Action, plan.Costs); err != nil {
			return result, err
		}
	}
	if plan.Refundable && len(plan.Costs) > 0 {
		if state.Hero == nil {
			return result, ErrOperationInvalid
		}
		spendID, err := s.ids.Next()
		if err != nil {
			return result, err
		}
		if err := s.repo.RecordSpend(ctx, role, spendID, state.Hero.GeneralID, plan.Costs); err != nil {
			return result, err
		}
		if !beforeRefund.UnverifiedWash && (startedWithoutRefunds || coverageBefore.Fingerprint != "" && coverageBefore.Fingerprint == beforeRefund.signature()) {
			if startedWithoutRefunds {
				coverageBefore = refundCoverage{}
			}
			covered, err := extendRefundCoverage(state.refundableState(*state.Hero), coverageBefore, plan.Costs)
			if err != nil {
				return result, err
			}
			meta.RefundCoverage = growMap(meta.RefundCoverage)
			meta.RefundCoverage[state.Hero.GeneralID] = covered
		}
	}
	if state.Hero != nil && oldStars != state.Hero.Stars {
		if err := s.assets.RecordGeneralStars(ctx, role, growthRequestID(req.RequestID, "stars"), state.Hero.GeneralID, state.Hero.Stars-oldStars, state.Hero.Stars); err != nil {
			return result, err
		}
	}
	if plan.StaminaBonus != nil {
		if s.staminaCap == nil {
			return result, ErrOperationLocked
		}
		if err := s.staminaCap(ctx, role, growthRequestID(req.RequestID, "stamina"), *plan.StaminaBonus); err != nil {
			return result, err
		}
	}
	first := meta.ID == 0
	if first {
		meta.ID, err = s.ids.Next()
		if err != nil {
			return result, err
		}
	}
	meta.Version++
	meta.Ranks, meta.Numbers, meta.PendingAffixes, meta.AcademyProjects = state.Ranks, state.Numbers, state.PendingAffixes, state.AcademyProjects
	meta.Residence = state.Residence
	if plan.MetadataOnly {
		err = s.repo.SaveMeta(ctx, role, meta, first)
	} else {
		err = s.persist(ctx, role, meta, state, loaded, first)
	}
	if err != nil {
		return result, err
	}
	for _, key := range sorted(state.Items) {
		if !loaded[key] {
			result.NewInstances = append(result.NewInstances, key)
		}
	}
	result.Version = meta.Version
	receipt := growthReceipt{ID: id, Hash: hash, Result: result}
	if plan.TargetRank > 0 {
		receipt.Upgrade = &growthUpgradeFact{ModuleID: req.ModuleID, TargetRank: plan.TargetRank}
	}
	if err := s.repo.SaveReceipt(ctx, role, req.RequestID, receipt); err != nil {
		return result, err
	}
	if err := s.recordGrowthFacts(ctx, role, state, req, priorFacts); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) persist(ctx context.Context, role model.Role, meta growthMeta, state *OperationState, loaded map[string]bool, first bool) error {
	for _, hero := range []*Hero{state.Hero, state.TargetHero} {
		if hero == nil {
			continue
		}
		if err := s.repo.SaveHero(ctx, role, *hero); err != nil {
			return err
		}
	}
	if err := s.repo.SaveItems(ctx, role, state.Items, loaded, s.ids); err != nil {
		return err
	}
	if err := s.repo.SaveAccount(ctx, role, state.Account); err != nil {
		return err
	}
	if err := s.repo.SaveMeta(ctx, role, meta, first); err != nil {
		return err
	}
	return s.dirty.MarkGrowthDirty(ctx, role)
}

func validateOperationRequest(req OperationRequest) error {
	if req.Count < 0 || req.Choice < 0 || (req.ModuleID != 9 && (req.Count != 0 || req.Choice != 0)) {
		return ErrOperationInvalid
	}
	if req.ProjectID != "" && (req.ModuleID != 20 || req.Action != "commission_start" || len(req.ProjectID) > 80) {
		return ErrOperationInvalid
	}
	if len(req.RequestID) == 0 || len(req.RequestID) > 64 || len(req.Action) == 0 || len(req.Action) > 32 || req.ExpectedVersion < 0 || req.GeneralID < 0 || req.TargetGeneralID < 0 || len(req.Ingredients) > 32 || len(req.KeepSlots) > 16 || len(req.Key) > 80 || len(req.Slot) > 32 || len(req.ItemID) > 80 || len(req.InstanceID) > 64 || len(req.Quote) > 128 {
		return ErrOperationInvalid
	}
	if strings.IndexFunc(req.RequestID, func(r rune) bool { return r < '!' || r > '~' }) != -1 || strings.IndexFunc(req.Action, func(r rune) bool { return (r < 'a' || r > 'z') && r != '_' }) != -1 {
		return ErrOperationInvalid
	}
	if req.Action == "rebirth" || req.Action == "inherit" {
		if req.GeneralID <= 0 || req.ModuleID != 0 {
			return ErrOperationInvalid
		}
		if req.Action == "rebirth" && req.TargetGeneralID != 0 || req.Action == "inherit" && (req.TargetGeneralID == 0 || req.TargetGeneralID == req.GeneralID) {
			return ErrOperationInvalid
		}
	} else if req.ModuleID <= 0 || req.TargetGeneralID != 0 {
		return ErrOperationInvalid
	}
	return nil
}

func growthRequestID(requestID, kind string) string {
	digest := sha256.Sum256([]byte(requestID + "\x00" + kind))
	return "growth.internal:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func operationRoll(n int) (int, error) {
	if n <= 0 {
		return 0, ErrOperationInvalid
	}
	value, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}
