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
	ErrCapacity = errors.New("背包空间不足，邮件奖励已保留")
)

type Category string

const (
	CategorySystem     Category = "system"
	CategoryRankReward Category = "rank_reward"
	CategoryPurchase   Category = "purchase"
	CategorySocial     Category = "social"
	CategoryMerge      Category = "merge"
)

func (c Category) valid() bool {
	switch c {
	case CategorySystem, CategoryRankReward, CategoryPurchase, CategorySocial, CategoryMerge:
		return true
	default:
		return false
	}
}

func (c Category) retainsPending() bool { return c == CategoryPurchase || c == CategoryMerge }

type Letter struct {
	ID        int64             `json:"mail_id,string"`
	Subject   string            `json:"subject"`
	Grants    []inventory.Delta `json:"grants"`
	CreatedAt time.Time         `json:"created_at"`
	ClaimedAt *time.Time        `json:"claimed_at,omitempty"`
	Category  Category          `json:"category,omitempty"`
	ExpiresAt *time.Time        `json:"expires_at,omitempty"`
	Ranked    bool              `json:"ranked,omitempty"`
}

func (l Letter) protectsGrants() bool {
	return l.Category.retainsPending() || l.ExpiresAt == nil
}

func (l Letter) pendingProtected() bool {
	return l.ClaimedAt == nil && l.Category.retainsPending() && len(l.Grants) > 0
}

func (l Letter) inboxView() Letter {
	if l.pendingProtected() {
		l.ExpiresAt = nil
	}
	return l
}

type Page struct {
	Letters []Letter `json:"letters"`
	Next    string   `json:"next,omitempty"`
}
