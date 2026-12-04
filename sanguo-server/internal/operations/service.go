package operations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

var (
	ErrInvalid  = errors.New("无效的运营请求")
	ErrTarget   = errors.New("区服未开放或收件角色不存在")
	ErrConflict = errors.New("批次编号已经使用，或预览名单已发生变化")
	ErrMissing  = errors.New("未找到运营批次")
)

type Recipient struct {
	OriginServerID int64 `json:"origin_server_id"`
	RoleID         int64 `json:"role_id,string"`
}

type Batch struct {
	BatchID      string            `json:"batch_id"`
	ServerID     int64             `json:"server_id"`
	Scope        string            `json:"scope,omitempty"`
	Recipients   []Recipient       `json:"recipients,omitempty"`
	Subject      string            `json:"subject,omitempty"`
	Grants       []inventory.Delta `json:"grants,omitempty"`
	Announcement string            `json:"announcement,omitempty"`
}

type Preview struct {
	BatchID        string      `json:"batch_id"`
	ServerID       int64       `json:"server_id"`
	RecipientCount int         `json:"recipient_count"`
	Recipients     []Recipient `json:"recipients"`
	PreviewHash    string      `json:"preview_hash"`
}

type Commit struct {
	Batch
	PreviewHash string `json:"preview_hash"`
}

type Receipt struct {
	Preview
	Operator    string    `json:"operator"`
	NoticeID    int64     `json:"notice_id,string,omitempty"`
	MailCount   int       `json:"mail_count"`
	DeliveryKey string    `json:"delivery_key,omitempty"`
	Committed   time.Time `json:"committed_at"`
}

type Directory interface {
	PlayableRoles(context.Context, int64, int, int64, int) ([]model.Role, error)
}

type Mailbox interface {
	Enqueue(context.Context, model.Role, string, string, []inventory.Delta) error
}

type Roster interface {
	GrantGenerals(context.Context, model.Role, string, int, int64) error
}

type Announcer interface {
	PublishOperationNotice(context.Context, int64, string, string, bool) (int64, error)
}

type Service struct {
	db       *sql.DB
	roles    Directory
	mail     Mailbox
	roster   Roster
	chat     Announcer
	moveable func(string) bool
	general  func(int) bool
	now      func() time.Time
}

func NewService(db *sql.DB, roles Directory, mail Mailbox, roster Roster, chat Announcer, moveable func(string) bool,
	general func(int) bool, now func() time.Time) *Service {
	if now == nil {
		now = clock.Now
	}
	return &Service{db, roles, mail, roster, chat, moveable, general, now}
}

func validBatchID(value string) bool {
	return value != "" && len(value) <= 64 && !strings.ContainsFunc(value, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_.:-", c))
	})
}

func validText(value string, maxRunes int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maxRunes && !strings.ContainsFunc(value, unicode.IsControl)
}

func (s *Service) normalize(batch Batch) (Batch, error) {
	batch.Subject, batch.Announcement = strings.TrimSpace(batch.Subject), strings.TrimSpace(batch.Announcement)
	if !validBatchID(batch.BatchID) || batch.ServerID <= 0 || batch.ServerID > math.MaxInt32 ||
		len(batch.Grants) > 128 || !validText(batch.Announcement, 240) || !validText(batch.Subject, 96) ||
		len(batch.Grants) == 0 && batch.Announcement == "" {
		return Batch{}, ErrInvalid
	}
	if len(batch.Grants) == 0 {
		if batch.Subject != "" || batch.Scope != "" || len(batch.Recipients) != 0 {
			return Batch{}, ErrInvalid
		}
	} else if batch.Subject == "" || (batch.Scope != "server" && batch.Scope != "roles") ||
		(batch.Scope == "roles") != (len(batch.Recipients) != 0) {
		return Batch{}, ErrInvalid
	}
	batch.Recipients = slices.Clone(batch.Recipients)
	slices.SortFunc(batch.Recipients, func(a, b Recipient) int {
		if a.RoleID == b.RoleID {
			return 0
		}
		if a.RoleID < b.RoleID {
			return -1
		}
		return 1
	})
	for i, role := range batch.Recipients {
		if role.RoleID <= 0 || role.OriginServerID <= 0 || role.OriginServerID > math.MaxInt32 ||
			i > 0 && batch.Recipients[i-1].RoleID == role.RoleID {
			return Batch{}, ErrInvalid
		}
	}
	batch.Grants = slices.Clone(batch.Grants)
	slices.SortFunc(batch.Grants, func(a, b inventory.Delta) int { return strings.Compare(a.Asset, b.Asset) })
	for i, grant := range batch.Grants {
		if grant.Amount <= 0 || (!s.moveable(grant.Asset) && !s.general(generalID(grant.Asset))) ||
			i > 0 && batch.Grants[i-1].Asset == grant.Asset {
			return Batch{}, ErrInvalid
		}
	}
	return batch, nil
}

func generalID(item string) int {
	matched, found := strings.CutPrefix(item, "general_")
	if !found {
		return 0
	}
	id, err := strconv.Atoi(matched)
	if err != nil || id <= 0 || strconv.Itoa(id) != matched {
		return 0
	}
	return id
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (s *Service) Preview(ctx context.Context, input Batch) (Preview, error) {
	batch, err := s.normalize(input)
	if err != nil {
		return Preview{}, err
	}
	var result Preview
	err = dbtx.Within(ctx, s.db, func(tx context.Context) error {
		var err error
		result, err = s.plan(tx, batch)
		return err
	})
	return result, err
}

func (s *Service) plan(ctx context.Context, batch Batch) (Preview, error) {
	var result = Preview{BatchID: batch.BatchID, ServerID: batch.ServerID, Recipients: []Recipient{}}
	var status int
	var opened time.Time
	err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, `SELECT status,opened_at FROM game_servers WHERE server_id=? FOR SHARE`,
		batch.ServerID).Scan(&status, &opened)
	if errors.Is(err, sql.ErrNoRows) {
		return Preview{}, ErrTarget
	}
	if err != nil {
		return Preview{}, err
	}
	if status != 1 && status != 4 || opened.After(s.now()) {
		return Preview{}, ErrTarget
	}
	switch batch.Scope {
	case "server":
		var after int64
		for {
			page, err := s.roles.PlayableRoles(ctx, batch.ServerID, 1, after, 256)
			if err != nil {
				return Preview{}, err
			}
			for _, role := range page {
				result.Recipients = append(result.Recipients, Recipient{role.OriginServerID, role.RoleID})
				after = role.RoleID
			}
			if len(page) < 256 {
				break
			}
		}
	case "roles":
		for _, role := range batch.Recipients {
			if err := s.validateRole(ctx, batch.ServerID, role, false); err != nil {
				return Preview{}, err
			}
			result.Recipients = append(result.Recipients, role)
		}
	}
	result.RecipientCount = len(result.Recipients)
	payload, err := json.Marshal(struct {
		Batch      Batch
		Recipients []Recipient
	}{batch, result.Recipients})
	if err != nil {
		return Preview{}, err
	}
	result.PreviewHash = digest(payload)
	return result, nil
}

func (s *Service) validateRole(ctx context.Context, server int64, role Recipient, lock bool) error {
	query := `SELECT player_id FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?`
	if lock {
		query += " FOR UPDATE"
	}
	var id int64
	err := dbtx.Queryer(ctx, s.db).QueryRowContext(ctx, query, server, role.OriginServerID, role.RoleID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTarget
	}
	return err
}

func (s *Service) Commit(ctx context.Context, input Commit, operator string) (Receipt, error) {
	batch, err := s.normalize(input.Batch)
	if err != nil {
		return Receipt{}, err
	}
	input.Batch = batch
	decoded, err := hex.DecodeString(input.PreviewHash)
	if err != nil || len(decoded) != sha256.Size || operator == "" {
		return Receipt{}, ErrInvalid
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return Receipt{}, err
	}
	fingerprint := digest(raw)
	var result Receipt
	err = dbtx.Within(ctx, s.db, func(tx context.Context) error {
		db := dbtx.Queryer(tx, s.db)
		const reserve = `INSERT INTO game_operation_batches(server_id,batch_id,fingerprint,operator_id,request_json)
			VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE batch_id=batch_id`
		if _, err := db.ExecContext(tx, reserve, batch.ServerID, batch.BatchID, fingerprint, operator, string(raw)); err != nil {
			return err
		}
		var previous string
		var receipt []byte
		err := db.QueryRowContext(tx, `SELECT fingerprint,result_json FROM game_operation_batches
			WHERE server_id=? AND batch_id=? FOR UPDATE`, batch.ServerID, batch.BatchID).Scan(&previous, &receipt)
		if err != nil {
			return err
		}
		if previous != fingerprint {
			return ErrConflict
		}
		if len(receipt) != 0 {
			return json.Unmarshal(receipt, &result)
		}
		plan, err := s.plan(tx, batch)
		if err != nil {
			return err
		}
		if plan.PreviewHash != input.PreviewHash || batch.Scope != "" && plan.RecipientCount == 0 {
			return ErrConflict
		}
		result = Receipt{Preview: plan, Operator: operator, Committed: s.now().UTC().Truncate(time.Microsecond)}
		if plan.RecipientCount > 0 {
			result.DeliveryKey = "operations:" + digest([]byte(strconv.FormatInt(batch.ServerID, 10)+"\x00"+batch.BatchID))
		}
		for _, recipient := range plan.Recipients {
			if err := s.deliver(tx, batch, recipient, result.DeliveryKey); err != nil {
				return err
			}
			result.MailCount++
		}
		if batch.Announcement != "" {
			result.NoticeID, err = s.chat.PublishOperationNotice(tx, batch.ServerID, batch.BatchID, batch.Announcement, result.MailCount > 0)
			if err != nil {
				return err
			}
		}
		body, err := json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = db.ExecContext(tx, `UPDATE game_operation_batches SET result_json=?,committed_at=?
			WHERE server_id=? AND batch_id=?`, string(body), result.Committed, batch.ServerID, batch.BatchID)
		return err
	})
	return result, err
}

func (s *Service) deliver(ctx context.Context, batch Batch, target Recipient, key string) error {
	if err := s.validateRole(ctx, batch.ServerID, target, true); err != nil {
		return err
	}
	role := model.Role{ServerID: batch.ServerID, OriginServerID: target.OriginServerID, RoleID: target.RoleID}
	var attachments []inventory.Delta
	for _, reward := range batch.Grants {
		if s.moveable(reward.Asset) {
			attachments = append(attachments, reward)
			continue
		}
		if err := s.roster.GrantGenerals(ctx, role, key+":"+reward.Asset, generalID(reward.Asset), reward.Amount); err != nil {
			return err
		}
	}
	return s.mail.Enqueue(ctx, role, key, batch.Subject, attachments)
}

func (s *Service) Receipt(ctx context.Context, server int64, batchID string) (Receipt, error) {
	if server <= 0 || server > math.MaxInt32 || !validBatchID(batchID) {
		return Receipt{}, ErrInvalid
	}
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT result_json FROM game_operation_batches
		WHERE server_id=? AND batch_id=? AND committed_at IS NOT NULL`, server, batchID).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, ErrMissing
	}
	if err != nil {
		return Receipt{}, err
	}
	var result Receipt
	if err := json.Unmarshal(body, &result); err != nil {
		return Receipt{}, err
	}
	return result, nil
}
