package recruit

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

func (s *Service) Synthesize(ctx context.Context, role model.Role, req SynthesizeRequest) (GeneralReceipt, error) {
	g, ok := s.rules.generals[req.GeneralID]
	if !ok || !validRequestID(req.RequestID, 64) {
		return GeneralReceipt{}, ErrInvalid
	}
	payload := requestPayload{Operation: "synthesize", GeneralID: g.id}
	return s.settleGeneral(ctx, role, publicScope, req.RequestID, payload, func(ctx context.Context, owned OwnedGeneral) (GeneralReceipt, error) {
		if owned.InstanceID != 0 {
			return GeneralReceipt{}, ErrAlreadyOwned
		}
		instance, err := s.newGeneral(g.id)
		if err != nil {
			return GeneralReceipt{}, err
		}
		shards := inventory.Delta{Asset: g.shard, Amount: -s.rules.unlockShards}
		ledgerID := ledgerRequestID(publicScope, req.RequestID, "synthesize", g.id)
		if err := s.assets.Apply(ctx, role, ledgerID, []inventory.Delta{shards}); err != nil {
			return GeneralReceipt{}, err
		}
		if err := s.insertGenerals(ctx, role, publicScope, req.RequestID, []OwnedGeneral{instance}); err != nil {
			return GeneralReceipt{}, err
		}
		return GeneralReceipt{RequestID: req.RequestID, GeneralID: g.id, Star: instance.Star, Shards: shards.Amount}, nil
	})
}

// GrantGenerals settles whole cards from a trusted reward source. The request ID includes that source and its grant line.
func (s *Service) GrantGenerals(ctx context.Context, role model.Role, requestID string, generalID int, quantity int64) error {
	g, ok := s.rules.generals[generalID]
	if !ok || !validRequestID(requestID, 128) || quantity <= 0 {
		return ErrInvalid
	}
	payload := requestPayload{Operation: "grant", GeneralID: generalID, Quantity: quantity}
	_, err := s.settleGeneral(ctx, role, grantScope, requestID, payload, func(ctx context.Context, owned OwnedGeneral) (GeneralReceipt, error) {
		duplicate := quantity
		if owned.InstanceID == 0 {
			instance, err := s.newGeneral(g.id)
			if err != nil {
				return GeneralReceipt{}, err
			}
			owned = instance
			if err := s.insertGenerals(ctx, role, grantScope, requestID, []OwnedGeneral{owned}); err != nil {
				return GeneralReceipt{}, err
			}
			duplicate--
		}
		if duplicate > math.MaxInt64/s.rules.duplicate {
			return GeneralReceipt{}, ErrInvalid
		}
		shards := duplicate * s.rules.duplicate
		if shards > 0 {
			ledgerID := ledgerRequestID(grantScope, requestID, "duplicates", g.id)
			if err := s.assets.Apply(ctx, role, ledgerID, []inventory.Delta{{Asset: g.shard, Amount: shards}}); err != nil {
				return GeneralReceipt{}, err
			}
		}
		return GeneralReceipt{RequestID: requestID, GeneralID: g.id, Star: owned.Star, Shards: shards}, nil
	})
	return err
}

// GrantGeneralStars spends a configured entitlement while preserving existing shards and growth.
func (s *Service) GrantGeneralStars(ctx context.Context, role model.Role, requestID string, generalID, targetStar int) error {
	g, ok := s.rules.generals[generalID]
	if !ok || !validRequestID(requestID, 128) || targetStar == 0 || s.rules.starGift[g.quality] != targetStar {
		return ErrInvalid
	}
	payload := requestPayload{Operation: "grant_stars", GeneralID: generalID, Target: targetStar}
	_, err := s.settleGeneral(ctx, role, grantScope, requestID, payload, func(ctx context.Context, owned OwnedGeneral) (GeneralReceipt, error) {
		if owned.Star >= targetStar {
			return GeneralReceipt{}, ErrAlreadyAtTarget
		}
		alreadyOwned := owned.InstanceID != 0
		if owned.InstanceID == 0 {
			instance, err := s.newGeneral(g.id)
			if err != nil {
				return GeneralReceipt{}, err
			}
			owned = instance
			if err := s.insertGenerals(ctx, role, grantScope, requestID, []OwnedGeneral{owned}); err != nil {
				return GeneralReceipt{}, err
			}
		}
		if err := s.repo.UpdateStars(ctx, role, g.id, owned.Star, targetStar); err != nil {
			return GeneralReceipt{}, err
		}
		ledgerID := ledgerRequestID(grantScope, requestID, "stars", g.id)
		if err := s.assets.RecordGeneralStars(ctx, role, ledgerID, g.id, targetStar-owned.Star, targetStar); err != nil {
			return GeneralReceipt{}, err
		}
		if alreadyOwned && s.panels != nil {
			if err := s.panels.MarkGrowthDirty(ctx, role); err != nil {
				return GeneralReceipt{}, err
			}
		}
		return GeneralReceipt{RequestID: requestID, GeneralID: g.id, Star: targetStar}, nil
	})
	return err
}

func (s *Service) settleGeneral(ctx context.Context, role model.Role, scope requestScope, requestID string, payload requestPayload, settle func(context.Context, OwnedGeneral) (GeneralReceipt, error)) (GeneralReceipt, error) {
	hash, err := payloadHash(payload)
	if err != nil {
		return GeneralReceipt{}, err
	}
	var result GeneralReceipt
	err = s.repo.Transact(ctx, role, func(ctx context.Context, _ int) error {
		existing, found, err := s.findReceipt(ctx, role, scope, requestID, hash)
		if err != nil {
			return err
		}
		if found {
			if existing.Result.General == nil {
				return fmt.Errorf("general receipt missing result")
			}
			result = *existing.Result.General
			return nil
		}
		owned, err := s.repo.FindOwned(ctx, role, []int{payload.GeneralID})
		if err != nil {
			return err
		}
		result, err = settle(ctx, owned[payload.GeneralID])
		if err != nil {
			return err
		}
		return s.saveReceipt(ctx, role, Receipt{Scope: scope, RequestID: requestID, Hash: hash, Result: receiptResult{General: &result}})
	})
	if err != nil {
		return GeneralReceipt{}, err
	}
	return result, nil
}

func (s *Service) newGeneral(generalID int) (OwnedGeneral, error) {
	id, err := s.ids.Next()
	if err != nil {
		return OwnedGeneral{}, err
	}
	return OwnedGeneral{InstanceID: id, GeneralID: generalID, Star: s.rules.initialStar}, nil
}

func (s *Service) insertGenerals(ctx context.Context, role model.Role, scope requestScope, requestID string, generals []OwnedGeneral) error {
	if len(generals) == 0 {
		return nil
	}
	if err := s.repo.InsertGenerals(ctx, role, generals); err != nil {
		return err
	}
	var ids [maxDrawCount]int
	for i, g := range generals {
		ids[i] = g.GeneralID
	}
	ledgerID := ledgerRequestID(scope, requestID, "ownership", 0)
	if err := s.assets.RecordGeneralGrants(ctx, role, ledgerID, ids[:len(generals)]); err != nil {
		return err
	}
	if s.events != nil {
		event := model.GameEvent{ID: model.EventKey("recruit.ownership:"+string(scope), requestID), At: s.now(), Progress: make([]model.ProgressFact, 0, len(generals))}
		for _, id := range ids[:len(generals)] {
			event.Progress = append(event.Progress, model.ProgressFact{Metric: "first_obtain_general", Amount: 1, Subject: strconv.Itoa(id)})
		}
		if err := s.events.RecordGameEvent(ctx, role, event); err != nil {
			return err
		}
	}
	if s.panels != nil {
		return s.panels.MarkGrowthDirty(ctx, role)
	}
	return nil
}
