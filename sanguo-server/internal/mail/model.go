package mail

import (
	"errors"
	"time"

	"sanguo-server/internal/inventory"
)

var (
	ErrInvalid  = errors.New("邮件参数无效")
	ErrNotFound = errors.New("邮件不存在")
	ErrConflict = errors.New("邮件编号与已有奖励冲突")
)

type Letter struct {
	ID        int64             `json:"mail_id,string"`
	Subject   string            `json:"subject"`
	Grants    []inventory.Delta `json:"grants"`
	CreatedAt time.Time         `json:"created_at"`
	ClaimedAt *time.Time        `json:"claimed_at,omitempty"`
	Ranked    bool              `json:"ranked,omitempty"`
}

type Page struct {
	Letters []Letter `json:"letters"`
	Next    string   `json:"next,omitempty"`
}
