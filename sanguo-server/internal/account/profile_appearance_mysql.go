package account

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) LoadAppearance(ctx context.Context, role model.Role) (appearanceProfile, error) {
	var profile appearanceProfile
	var earned []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT frame_id,title_id,earned_json
		FROM account_appearance WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).
		Scan(&profile.FrameID, &profile.TitleID, &earned)
	if errors.Is(err, sql.ErrNoRows) {
		return appearanceProfile{}, nil
	}
	if err != nil {
		return appearanceProfile{}, err
	}
	if err := json.Unmarshal(earned, &profile.Earned); err != nil {
		return appearanceProfile{}, err
	}
	return profile, nil
}

func (r *MySQLRepo) SaveAppearance(ctx context.Context, role model.Role, profile appearanceProfile) error {
	raw, err := json.Marshal(profile.Earned)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO account_appearance
		(origin_server_id,role_id,frame_id,title_id,earned_json) VALUES (?,?,?,?,?)
		ON DUPLICATE KEY UPDATE frame_id=VALUES(frame_id),title_id=VALUES(title_id),earned_json=VALUES(earned_json)`,
		role.OriginServerID, role.RoleID, profile.FrameID, profile.TitleID, string(raw))
	return err
}
