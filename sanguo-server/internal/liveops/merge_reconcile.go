package liveops

import (
	"context"
	"fmt"
	"sanguo-server/internal/pkg/dbtx"
)

func (s *MergeService) snapshot(ctx context.Context, plan MergePlan) (MergeSnapshot, error) {
	var result MergeSnapshot
	executor := dbtx.Queryer(ctx, s.db)
	const wallet = `SELECT COALESCE(SUM(hot),0),COALESCE(SUM(cold),0),
	 CAST(COALESCE(SUM(dragon_jade),0) AS CHAR),CAST(COALESCE(SUM(gold),0) AS CHAR),CAST(COALESCE(SUM(copper),0) AS CHAR),CAST(COALESCE(SUM(sheji_coins),0) AS CHAR),
	 CAST(COALESCE(SUM(sandtable_merit),0) AS CHAR),CAST(COALESCE(SUM(imperial_seal),0) AS CHAR),CAST(COALESCE(SUM(stamina),0) AS CHAR)
	 FROM (
	 SELECT 1 AS hot,0 AS cold,p.dragon_jade,p.gold,p.copper,p.sheji_coins,p.sandtable_merit,p.imperial_seal,p.stamina
	 FROM players p JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=p.player_id
	 UNION ALL
	 SELECT 0,1,p.dragon_jade,p.gold,p.copper,p.sheji_coins,p.sandtable_merit,p.imperial_seal,p.stamina
	 FROM merge_cold_players p JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=p.player_id
	 ) bal`
	if err := executor.QueryRowContext(ctx, wallet, plan.ID, plan.ID).Scan(&result.Hot, &result.Cold, &result.Wallet[0], &result.Wallet[1], &result.Wallet[2], &result.Wallet[3], &result.Wallet[4], &result.Wallet[5], &result.Wallet[6]); err != nil {
		return result, fmt.Errorf("snapshot wallets: %w", err)
	}
	for _, item := range []struct {
		table, col string
		count      *int64
		amount     *string
	}{
		{"player_items", "player_id", &result.LegacyItems, &result.LegacyUnits},
		{"inventory_stacks", "player_id", &result.Stacks, &result.StackUnits},
		{"inventory_overflow", "player_id", &result.Overflow, &result.OverflowUnits},
		{"player_generals", "player_id", &result.Generals, nil},
		{"player_formations", "player_id", &result.Formations, nil},
		{"recruit_receipts", "role_id", &result.GeneralAudits, nil},
		{"commercial_orders", "role_id", &result.PaidOrders, nil},
	} {
		suffix := ` FROM ` + item.table + ` a JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=a.` + item.col
		var err error
		if item.amount == nil {
			err = executor.QueryRowContext(ctx, `SELECT COUNT(*)`+suffix, plan.ID).Scan(item.count)
		} else {
			err = executor.QueryRowContext(ctx, `SELECT COUNT(*),CAST(COALESCE(SUM(a.amount),0) AS CHAR)`+suffix, plan.ID).Scan(item.count, item.amount)
		}
		if err != nil {
			return result, fmt.Errorf("snapshot %s: %w", item.table, err)
		}
	}
	const ledger = `SELECT COUNT(*),CAST(COALESCE(SUM(l.delta),0) AS CHAR),COALESCE(MAX(l.id),0)
	 FROM currency_ledger l JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=l.player_id AND r.origin_server_id=l.origin_server_id`
	if err := executor.QueryRowContext(ctx, ledger, plan.ID).Scan(&result.LedgerRows, &result.LedgerDelta, &result.LedgerWatermark); err != nil {
		return result, err
	}
	const mail = `SELECT COUNT(*),COALESCE(SUM(a.claimed_at IS NULL),0) FROM game_mail a JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=a.role_id AND r.origin_server_id=a.origin_server_id`
	if err := executor.QueryRowContext(ctx, mail, plan.ID).Scan(&result.Mail, &result.UnclaimedMail); err != nil {
		return result, err
	}
	for _, step := range []struct{ table, col string }{
		{"inventory_receipts", "player_id"}, {"pve_receipts", "role_id"}, {"game_account_commands", "role_id"}, {"formation_commands", "role_id"},
		{"growth_operation_receipts", "role_id"}, {"imperial_commands", "role_id"}, {"arena_receipts", "role_id"}, {"sheji_receipts", "role_id"}, {"sandtable_requests", "role_id"},
		{"liveops_task_receipts", "role_id"}, {"chat_action_receipts", "role_id"}, {"commercial_commands", "role_id"},
	} {
		var count int64
		sql := `SELECT COUNT(*) FROM ` + step.table + ` a JOIN merge_batch_roles r ON r.batch_id=? AND r.role_id=a.` + step.col + ` AND r.origin_server_id=a.origin_server_id`
		if err := executor.QueryRowContext(ctx, sql, plan.ID).Scan(&count); err != nil {
			return result, fmt.Errorf("snapshot claims %s: %w", step.table, err)
		}
		result.GrantedHistories += count
	}
	marks, args := mergeList(plan.Request.Sources)
	if err := executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM legions WHERE server_id IN `+marks, args...).Scan(&result.Legions); err != nil {
		return result, err
	}
	if err := executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM legion_members WHERE server_id IN `+marks, args...).Scan(&result.Members); err != nil {
		return result, err
	}
	const frozen = `SELECT CAST(COALESCE(SUM(x.price),0) AS CHAR) FROM imperial_state state
	 CROSS JOIN JSON_TABLE(state.body_json,'$.Auction.*.Lots[*]' COLUMNS (price BIGINT PATH '$.Price', done BOOL PATH '$.Done')) AS x
	 WHERE state.scope_id=0 AND state.state_key LIKE 'war:%' AND x.done=FALSE AND state.server_id IN `
	if err := executor.QueryRowContext(ctx, frozen+marks, args...).Scan(&result.FrozenGold); err != nil {
		return result, fmt.Errorf("snapshot auction escrow: %w", err)
	}
	return result, nil
}
