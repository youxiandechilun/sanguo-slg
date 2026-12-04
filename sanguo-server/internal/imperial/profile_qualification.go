package imperial

import (
	"context"
	"strconv"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

// WonTopDivision reports a settled championship by an original role that
// deployed a team for the winning legion in the division starting at rank one.
func (r *MySQLRepo) WonTopDivision(ctx context.Context, role model.Role) (bool, error) {
	roleID := strconv.FormatInt(role.RoleID, 10)
	origin := strconv.FormatInt(role.OriginServerID, 10)
	unit := "$.Final[0].Teams." + strconv.Quote(roleID)
	const query = `SELECT EXISTS(
		SELECT 1 FROM imperial_state
		WHERE scope_id=0 AND state_key LIKE 'war:%'
		AND JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.Settled'))='true'
		AND JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.Final[0].StartRank'))='1'
		AND JSON_UNQUOTE(JSON_EXTRACT(body_json,?))=?
		AND JSON_UNQUOTE(JSON_EXTRACT(body_json,?))=?
		AND JSON_EXTRACT(body_json,'$.Ranked[0]')>0
		AND JSON_EXTRACT(body_json,?)=JSON_EXTRACT(body_json,'$.Ranked[0]')
	)`
	var won bool
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, query, unit+".Role.role_id", roleID,
		unit+".Role.origin_server_id", origin, unit+".Legion").Scan(&won)
	return won, err
}
