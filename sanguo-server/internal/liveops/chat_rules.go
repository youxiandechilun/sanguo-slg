package liveops

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type ChatRules struct {
	Social struct {
		Channels       []string `json:"channels"`
		WorldLevel     int      `json:"world_min_level"`
		StrangerLevel  int      `json:"stranger_whisper_min_level"`
		WorldSeconds   int64    `json:"world_interval_seconds"`
		WhisperSeconds int64    `json:"whisper_interval_seconds"`
		MaxChars       int      `json:"max_chars"`
		Friends        int      `json:"friend_cap"`
		DailyInvites   int      `json:"friend_request_daily_cap"`
		Blocks         int      `json:"blacklist_cap"`
		RiskWindow     int64    `json:"risk_window_seconds"`
		RiskRecipients int      `json:"distinct_stranger_recipients_threshold"`
		MuteMinutes    int64    `json:"shadow_review_ttl_minutes"`
		Normalize      string   `json:"normalize"`
		Reviewers      []string `json:"moderation_roles"`
	} `json:"social"`
	Notices struct {
		Queue    int   `json:"max_visible_queue"`
		Display  int   `json:"display_seconds"`
		Collapse int64 `json:"collapse_same_subject_seconds"`
		Triggers []struct {
			ID string `json:"id"`
		} `json:"triggers"`
	} `json:"notices"`
	channels  map[string]bool
	notices   map[string]bool
	reviewers map[string]bool
}

func LoadChatRules(dir string) (*ChatRules, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "legion_operations.json"))
	if err != nil {
		return nil, err
	}
	var r ChatRules
	if err = json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	r.channels, r.notices, r.reviewers = make(map[string]bool), make(map[string]bool), make(map[string]bool)
	for _, item := range r.Social.Channels {
		r.channels[item] = true
	}
	for _, item := range r.Notices.Triggers {
		r.notices[item.ID] = true
	}
	for _, item := range r.Social.Reviewers {
		r.reviewers[item] = true
	}
	for _, channel := range []string{chatWorld, chatLegion, chatWhisper, chatSystem} {
		if !r.channels[channel] {
			return nil, fmt.Errorf("invalid chat channel %s", channel)
		}
	}
	if r.Social.Normalize != "NFKC" || r.Social.WorldLevel < 1 || r.Social.StrangerLevel < 1 || r.Social.WorldSeconds < 1 || r.Social.WhisperSeconds < 1 || r.Social.MaxChars < 1 || r.Social.MaxChars > 1000 || r.Social.Friends < 1 || r.Social.Blocks < 1 || r.Social.DailyInvites < 1 || r.Social.MuteMinutes < 1 || r.Social.RiskRecipients < 1 || r.Social.RiskWindow < 1 || r.Notices.Queue < 1 || r.Notices.Queue > 30 || r.Notices.Display < 1 || r.Notices.Collapse < 1 {
		return nil, fmt.Errorf("invalid chat policy configuration")
	}
	return &r, nil
}

var externalContact = regexp.MustCompile(`(?i)(?:微信|wechat|weixin|vx|v信|qq|q群|群号|邮箱)\s*[:=\-]?\s*[a-z0-9_@.\-]{5,}|https?://[a-z0-9][a-z0-9.\-]+|[a-z0-9_.+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)

var externalConduct = []string{"加群", "入群", "拉人", "进群", "进服", "转服", "来玩", "来我们", "招募", "代充", "私下交易", "返利", "买号", "卖号", "交易", "加我", "进我们", "加入我们", "join us", "buy account", "sell account"}

func chatText(raw string, maxLen int) (string, string, error) {
	visible := strings.TrimSpace(raw)
	if visible == "" || !utf8.ValidString(visible) || utf8.RuneCountInString(visible) > maxLen || strings.ContainsFunc(visible, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", "", ErrChatInvalid
	}
	normal := strings.Join(strings.Fields(strings.ToLower(norm.NFKC.String(visible))), " ")
	return visible, normal, nil
}

func contactAndInvitation(normal string) bool {
	if !externalContact.MatchString(normal) {
		return false
	}
	for _, term := range externalConduct {
		if strings.Contains(normal, term) {
			return true
		}
	}
	return false
}

func validChatRequest(key string) bool {
	if len(key) < 1 || len(key) > 64 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == ':' || c == '.') {
			return false
		}
	}
	return true
}
