package imperial

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type BattleReportSummary struct {
	ID         int64     `json:"report_id,string"`
	Mode       string    `json:"mode"`
	PlayedAt   time.Time `json:"played_at"`
	WinnerSide int       `json:"winner_side"`
	ViewerSide int       `json:"viewer_side"`
}

type BattleReportList struct {
	Reports []BattleReportSummary `json:"reports"`
}

type BattleReport struct {
	BattleReportSummary
	Phase        string              `json:"phase"`
	RoomIndex    int                 `json:"room_index"`
	Node         string              `json:"node"`
	Attacker     BattleParticipant   `json:"attacker"`
	Defender     BattleParticipant   `json:"defender"`
	Presentation BattlePresentation  `json:"presentation"`
	Replay       battle.BattleReplay `json:"replay"`
}

type BattleParticipant struct {
	ServerID       int64 `json:"server_id"`
	OriginServerID int64 `json:"origin_server_id"`
	RoleID         int64 `json:"role_id,string"`
	LegionID       int64 `json:"legion_id,string"`
}

type BattlePresentation struct {
	SceneType     string              `json:"scene_type"`
	ConfigVersion string              `json:"config_version"`
	InitialUnits  []BattleInitialUnit `json:"initial_units"`
}

type BattleInitialUnit struct {
	UnitID    string           `json:"unit_id"`
	GeneralID int              `json:"general_id"`
	Name      string           `json:"name"`
	Side      int              `json:"side"`
	Row       int              `json:"row"`
	Col       int              `json:"col"`
	Troop     battle.TroopType `json:"troop"`
}

func createBattleReport(a, b warTeam, room *warRoom, node, version string, at int64,
	attack, defense []battle.SquadUnit, replay battle.BattleReplay) BattleReport {
	participant := func(team warTeam) BattleParticipant {
		return BattleParticipant{ServerID: team.Role.ServerID, OriginServerID: team.Role.OriginServerID, RoleID: team.Role.RoleID, LegionID: team.Legion}
	}
	initial := make([]BattleInitialUnit, 0, len(attack)+len(defense))
	for _, team := range [2][]battle.SquadUnit{attack, defense} {
		for _, unit := range team {
			initial = append(initial, BattleInitialUnit{
				UnitID: unit.UnitID, GeneralID: unit.GeneralID, Name: unit.Name, Side: unit.Side,
				Row: unit.Row, Col: unit.Col, Troop: unit.Troop,
			})
		}
	}
	return BattleReport{
		BattleReportSummary: BattleReportSummary{Mode: "imperial", PlayedAt: time.Unix(at, 0).UTC(), WinnerSide: replay.WinnerSide},
		Phase:               room.Phase, RoomIndex: room.Index, Node: node, Attacker: participant(a), Defender: participant(b),
		Presentation: BattlePresentation{SceneType: "imperial", ConfigVersion: version, InitialUnits: initial},
		Replay:       replay,
	}
}

func (s *Service) WithReportWindow(retention time.Duration, limit int) *Service {
	s.reportRetention, s.reportLimit = retention, limit
	return s
}

func (s *Service) Reports(ctx context.Context, role model.Role) (BattleReportList, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 {
		return BattleReportList{}, ErrInvalid
	}
	if s.reportRetention <= 0 || s.reportLimit <= 0 {
		return BattleReportList{}, ErrLocked
	}
	reports, err := s.repo.RecentBattleReports(ctx, role, s.now().UTC().Add(-s.reportRetention), s.reportLimit)
	return BattleReportList{Reports: reports}, err
}

func (s *Service) Report(ctx context.Context, role model.Role, id int64) (BattleReport, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 || id <= 0 {
		return BattleReport{}, ErrInvalid
	}
	if s.reportRetention <= 0 || s.reportLimit <= 0 {
		return BattleReport{}, ErrLocked
	}
	return s.repo.RecentBattleReport(ctx, role, id, s.now().UTC().Add(-s.reportRetention), s.reportLimit)
}

func (r *MySQLRepo) SaveBattleReport(ctx context.Context, key string, report BattleReport) error {
	return r.Within(ctx, func(tx context.Context) error {
		id, err := r.ids.Next()
		if err != nil {
			return err
		}
		report.ID = id
		payload, err := json.Marshal(report)
		if err != nil {
			return err
		}
		db := dbtx.Queryer(tx, r.db)
		if _, err := db.ExecContext(tx, `INSERT INTO imperial_battle_reports (id,server_id,battle_key,payload_json) VALUES(?,?,?,?)`,
			id, report.Attacker.ServerID, key, string(payload)); err != nil {
			return err
		}
		_, err = db.ExecContext(tx, `INSERT INTO imperial_battle_report_roles
			(report_id,origin_server_id,role_id,played_at,viewer_side,winner_side) VALUES (?,?,?,?,0,?),(?,?,?,?,1,?)`,
			id, report.Attacker.OriginServerID, report.Attacker.RoleID, report.PlayedAt, report.WinnerSide,
			id, report.Defender.OriginServerID, report.Defender.RoleID, report.PlayedAt, report.WinnerSide)
		return err
	})
}

const recentBattleReportWindow = `
	FROM imperial_battle_report_roles
	WHERE origin_server_id=? AND role_id=? AND played_at>=?
	ORDER BY played_at DESC,report_id DESC
	LIMIT ?`

func (r *MySQLRepo) RecentBattleReports(ctx context.Context, role model.Role, cutoff time.Time, limit int) ([]BattleReportSummary, error) {
	const query = "SELECT report_id,played_at,viewer_side,winner_side" + recentBattleReportWindow
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reports := make([]BattleReportSummary, 0, limit)
	for rows.Next() {
		row := BattleReportSummary{Mode: "imperial"}
		if err := rows.Scan(&row.ID, &row.PlayedAt, &row.ViewerSide, &row.WinnerSide); err != nil {
			return nil, err
		}
		row.PlayedAt = row.PlayedAt.UTC()
		reports = append(reports, row)
	}
	return reports, rows.Err()
}

func (r *MySQLRepo) RecentBattleReport(ctx context.Context, role model.Role, id int64, cutoff time.Time, limit int) (BattleReport, error) {
	const query = `SELECT r.payload_json,recent.viewer_side FROM imperial_battle_reports r
		JOIN (SELECT report_id,viewer_side` + recentBattleReportWindow + `) recent ON r.id=recent.report_id WHERE recent.report_id=?`
	var raw []byte
	var side int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, role.OriginServerID, role.RoleID, cutoff, limit, id).Scan(&raw, &side)
	if errors.Is(err, sql.ErrNoRows) {
		return BattleReport{}, ErrNotFound
	}
	if err != nil {
		return BattleReport{}, err
	}
	var result BattleReport
	if err := json.Unmarshal(raw, &result); err != nil {
		return BattleReport{}, err
	}
	result.ViewerSide = side
	return result, nil
}
