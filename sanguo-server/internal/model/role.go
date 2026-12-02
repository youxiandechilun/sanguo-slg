package model

// Role identifies the logical server that serves a role and its permanent origin.
type Role struct {
	ServerID       int64 `json:"server_id"`
	OriginServerID int64 `json:"origin_server_id"`
	RoleID         int64 `json:"role_id"`
}
