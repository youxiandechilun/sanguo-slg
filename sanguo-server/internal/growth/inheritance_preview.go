package growth

import (
	"context"
	"errors"
	"maps"
	"math"

	"sanguo-server/internal/model"
)

type InheritancePreview struct {
	Version                       int64    `json:"version"`
	Source                        *Hero    `json:"source"`
	Target                        *Hero    `json:"target"`
	CanSubmit                     bool     `json:"can_submit"`
	Reason                        string   `json:"reason,omitempty"`
	SourceAfter                   *Hero    `json:"source_after,omitempty"`
	TargetAfter                   *Hero    `json:"target_after,omitempty"`
	TransferredStratagemInstances []string `json:"transferred_stratagem_instances,omitempty"`
}

type inheritanceBlock struct {
	cause  error
	reason string
}

func (e *inheritanceBlock) Error() string { return e.reason }
func (e *inheritanceBlock) Unwrap() error { return e.cause }

func (s *Service) PreviewInheritance(ctx context.Context, role model.Role, source, target int) (InheritancePreview, error) {
	var result InheritancePreview
	if source <= 0 || target <= 0 || source == target {
		return result, ErrOperationInvalid
	}
	req := OperationRequest{Action: "inherit", GeneralID: source, TargetGeneralID: target}
	err := s.repo.Transact(ctx, role, func(ctx context.Context, owner roleState) error {
		meta, state, err := s.load(ctx, role, owner, req)
		if err != nil {
			return err
		}
		result = InheritancePreview{Version: meta.Version, Source: state.Hero, Target: state.TargetHero}
		if meta.Version == math.MaxInt64 {
			result.Reason = "当前养成版本无法继续更新"
			return nil
		}
		sourceAfter, targetAfter := *state.Hero, *state.TargetHero
		projection := state
		projection.Hero = &sourceAfter
		projection.TargetHero = &targetAfter
		projection.Account.PeakAwakening = maps.Clone(state.Account.PeakAwakening)
		projection.Items = maps.Clone(state.Items)
		if err := s.prepareInheritance(ctx, role, meta, &projection, state.refundableState(*state.Hero)); err != nil {
			var blocked *inheritanceBlock
			if errors.As(err, &blocked) {
				result.Reason = blocked.reason
				return nil
			}
			return err
		}
		result.CanSubmit = true
		result.SourceAfter, result.TargetAfter = &sourceAfter, &targetAfter
		for _, id := range sorted(projection.Items) {
			item := projection.Items[id]
			if item.Kind == "stratagem" && state.Items[id].GeneralID == source && item.GeneralID == target {
				result.TransferredStratagemInstances = append(result.TransferredStratagemInstances, id)
			}
		}
		return nil
	})
	return result, err
}

func (s *Service) prepareInheritance(ctx context.Context, role model.Role, meta growthMeta,
	state *OperationState, sourceRefund refundableFingerprint) error {
	target := state.TargetHero.GeneralID
	targetSpends, err := s.repo.Refundable(ctx, role, target)
	if err != nil {
		return err
	}
	if err := verifyGrowthRefund(state.refundableState(*state.TargetHero), meta.RefundCoverage[target], targetSpends); err != nil {
		return &inheritanceBlock{err, "目标武将的历史投入需要核对，暂不能继承"}
	}
	if sourceRefund.UnverifiedWash {
		return &inheritanceBlock{ErrGrowthRefundUnverified, "来源武将的历史洗练投入需要核对，暂不能继承"}
	}
	if validator, ok := s.rules.(interface {
		ValidateInheritance(Account, Hero, Hero) error
	}); ok {
		if err := validator.ValidateInheritance(state.Account, *state.Hero, *state.TargetHero); err != nil {
			return err
		}
	}
	return inheritHero(state)
}
