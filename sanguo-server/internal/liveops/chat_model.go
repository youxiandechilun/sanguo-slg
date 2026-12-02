package liveops

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

var (
	ErrChatInvalid    = errors.New("聊天请求无效")
	ErrChatPermission = errors.New("当前没有该频道或联系权限")
	ErrChatLimited    = errors.New("发送太频繁，请稍后再试")
	ErrChatNotFound   = errors.New("聊天消息或联系人不存在")
	ErrChatConflict   = errors.New("聊天请求编号已用于其他内容")
)

type ChatIdentity interface {
	Progress(context.Context, model.Role) (account.State, error)
	Authenticate(context.Context, string) (model.Role, error)
}

type ChatDirectory interface {
	RoleOnServer(context.Context, int64, int64) (model.Role, error)
	LegionAudience(context.Context, int64, int64) ([]int64, error)
}

type ChatIDs interface{ Next() (int64, error) }

type ChatMessage struct {
	ID       int64       `json:"message_id,string"`
	Channel  string      `json:"channel"`
	SenderID int64       `json:"sender_role_id,string,omitempty"`
	PeerID   int64       `json:"peer_role_id,string,omitempty"`
	Nickname string      `json:"nickname,omitempty"`
	Text     string      `json:"text"`
	At       time.Time   `json:"sent_at"`
	Notice   *NoticeView `json:"notice,omitempty"`
}

type NoticeView struct {
	Kind           string `json:"kind"`
	Subject        string `json:"subject"`
	Entry          string `json:"entry"`
	DisplaySeconds int    `json:"display_seconds"`
}

type ChatCommand struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	Channel   string `json:"channel,omitempty"`
	Text      string `json:"text,omitempty"`
	PeerID    int64  `json:"peer_role_id,string,omitempty"`
	MessageID int64  `json:"message_id,string,omitempty"`
	Before    int64  `json:"before,string,omitempty"`
}

type ChatResult struct {
	Message  *ChatMessage  `json:"message,omitempty"`
	Messages []ChatMessage `json:"messages,omitempty"`
	Contacts []ChatContact `json:"contacts,omitempty"`
	Next     string        `json:"next,omitempty"`
	Status   string        `json:"status,omitempty"`
}

type ChatContact struct {
	PeerID   int64 `json:"peer_role_id,string"`
	Friend   bool  `json:"friend"`
	Incoming bool  `json:"incoming"`
	Outgoing bool  `json:"outgoing"`
	Blocked  bool  `json:"blocked"`
}

const (
	chatWorld   = "world"
	chatLegion  = "legion"
	chatWhisper = "whisper"
	chatSystem  = "system"
)

type chatVisibility uint8

const (
	chatVisible chatVisibility = iota
	chatHeld
	chatRejected
)

type chatStored struct {
	Message                ChatMessage
	Origin, Server, Legion int64
	NormalText             [32]byte
	Visibility             chatVisibility
	Stranger               bool
}

type chatPair struct{ Low, High int64 }

type chatRelation struct {
	ID        int64
	Pair      chatPair
	Friend    bool
	Requester int64
	Blocks    uint8
}

func makeChatPair(a, b int64) chatPair { return chatPair{min(a, b), max(a, b)} }

func (r chatRelation) flag(actor int64) uint8 {
	if actor == r.Pair.Low {
		return 1
	}
	return 2
}

func (r chatRelation) contact(actor int64) ChatContact {
	peer := r.Pair.Low
	if actor == peer {
		peer = r.Pair.High
	}
	return ChatContact{PeerID: peer, Friend: r.Friend, Incoming: r.Requester == peer, Outgoing: r.Requester == actor, Blocked: r.Blocks&r.flag(actor) != 0}
}

type chatDelivery struct {
	ID       int64       `json:"delivery_id"`
	Server   int64       `json:"server_id"`
	Audience []int64     `json:"audience,omitempty"`
	Message  ChatMessage `json:"message"`
}
