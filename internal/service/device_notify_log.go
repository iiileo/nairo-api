package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nairo/api_service/ent"
	"nairo/api_service/ent/paymentaccount"
	"nairo/api_service/internal/mysql"
	"nairo/api_service/internal/snowflake"
	"nairo/api_service/internal/timezone"
)

// DeviceNotifyRecordInput App 经 WS 或 HTTP 上报的设备通知入参。
type DeviceNotifyRecordInput struct {
	Source       string
	DeviceID     string
	PackageName  string
	AppLabel     string
	Title        string
	Body         string
	Ticker       string
	PostedAtMs   int64
	Channel      string
	AmountHint   string
	Matched      bool
	MatchStatus  string
	MatchKeyword string
	MatchReason  string
	RawKey       string
}

// DeviceNotifyLogItem 返回给 Console HTTP API 的设备通知记录。
type DeviceNotifyLogItem struct {
	ID           string `json:"id"`
	AccountID    string `json:"account_id"`
	CallbackID   string `json:"callback_id"`
	DeviceID     string `json:"device_id,omitempty"`
	Source       string `json:"source"`
	PackageName  string `json:"package_name"`
	AppLabel     string `json:"app_label"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Ticker       string `json:"ticker,omitempty"`
	Channel      string `json:"channel"`
	AmountHint   string `json:"amount_hint,omitempty"`
	Matched      bool   `json:"matched"`
	MatchStatus  string `json:"match_status,omitempty"`
	MatchKeyword string `json:"match_keyword,omitempty"`
	MatchReason  string `json:"match_reason,omitempty"`
	RawKey       string `json:"raw_key,omitempty"`
	PostedAt     string `json:"posted_at"`
	CreatedAt    string `json:"created_at"`
}

type DeviceNotifyService struct {
	db *mysql.Client
}

func NewDeviceNotifyService(db *mysql.Client) *DeviceNotifyService {
	return &DeviceNotifyService{db: db}
}

var reasonKeywordRe = regexp.MustCompile(`(?:关键词|忽略词)「([^」]+)」`)

// ExtractKeywordFromReason 兼容旧版 App 未显式传 match_keyword 时，从 match_reason 提取命中关键字。
func ExtractKeywordFromReason(reason string) string {
	m := reasonKeywordRe.FindStringSubmatch(strings.TrimSpace(reason))
	if len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// Record 将 App 经 WS 或 HTTP 上报的通知写入 device_notify_logs（按 account_id + raw_key 去重）。
// 返回 (skipped, err)：空通知或重复通知时 skipped=true。
func (s *DeviceNotifyService) Record(ctx context.Context, acc *ent.PaymentAccount, in DeviceNotifyRecordInput) (bool, error) {
	if s == nil || s.db == nil || s.db.DB() == nil || acc == nil {
		return false, fmt.Errorf("device notify service not ready")
	}
	title := truncateRunes(in.Title, 250)
	body := strings.TrimSpace(in.Body)
	ticker := truncateRunes(in.Ticker, 250)
	if title == "" && body == "" && ticker == "" {
		return true, nil
	}

	rawKey := truncateRunes(in.RawKey, 250)
	sqlDB := s.db.DB()
	if rawKey != "" {
		var exists int
		err := sqlDB.QueryRowContext(
			ctx,
			`SELECT 1 FROM device_notify_logs WHERE account_id = ? AND raw_key = ? LIMIT 1`,
			acc.ID, rawKey,
		).Scan(&exists)
		if err == nil && exists == 1 {
			return true, nil
		}
	}

	source := strings.ToLower(strings.TrimSpace(in.Source))
	if source != "http" && source != "ws" {
		source = "ws"
	}
	channel := strings.ToLower(strings.TrimSpace(in.Channel))
	if channel == "" {
		channel = "other"
	}
	keyword := truncateRunes(in.MatchKeyword, 120)
	reason := truncateRunes(in.MatchReason, 500)
	if keyword == "" {
		keyword = truncateRunes(ExtractKeywordFromReason(reason), 120)
	}

	postedAt := time.Now().In(timezone.Location())
	if in.PostedAtMs > 0 {
		postedAt = time.UnixMilli(in.PostedAtMs).In(timezone.Location())
	}
	createdAt := time.Now().In(timezone.Location())

	id, err := snowflake.NextID()
	if err != nil {
		return false, err
	}
	matchedInt := 0
	if in.Matched {
		matchedInt = 1
	}

	_, err = sqlDB.ExecContext(
		ctx,
		`INSERT INTO device_notify_logs (
			id, user_id, account_id, callback_id, device_id, source,
			package_name, app_label, title, body, ticker, channel,
			amount_hint, matched, match_status, match_keyword, match_reason,
			raw_key, posted_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id,
		acc.UserID,
		acc.ID,
		acc.CallbackID,
		truncateRunes(in.DeviceID, 120),
		source,
		truncateRunes(in.PackageName, 120),
		truncateRunes(in.AppLabel, 60),
		title,
		body,
		ticker,
		truncateRunes(channel, 16),
		truncateRunes(in.AmountHint, 32),
		matchedInt,
		truncateRunes(in.MatchStatus, 32),
		keyword,
		reason,
		rawKey,
		postedAt,
		createdAt,
	)
	if err != nil {
		return false, err
	}
	return false, nil
}

func (s *DeviceNotifyService) ensureOwner(ctx context.Context, userID, accountID int64) error {
	if userID <= 0 || accountID <= 0 {
		return ErrNotFound
	}
	ok, err := s.db.Ent().PaymentAccount.Query().
		Where(paymentaccount.IDEQ(accountID), paymentaccount.UserIDEQ(userID)).
		Exist(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// ListByAccount 查询指定监控设备的通知入库记录（按通知时间倒序）。
func (s *DeviceNotifyService) ListByAccount(
	ctx context.Context,
	userID, accountID int64,
	onlyMatched bool,
	limit int,
) ([]DeviceNotifyLogItem, error) {
	if err := s.ensureOwner(ctx, userID, accountID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}

	query := `SELECT
		id, account_id, callback_id, device_id, source,
		package_name, app_label, title, body, ticker, channel,
		amount_hint, matched, match_status, match_keyword, match_reason,
		raw_key, posted_at, created_at
	FROM device_notify_logs
	WHERE user_id = ? AND account_id = ?`
	args := []any{userID, accountID}
	if onlyMatched {
		query += ` AND matched = 1`
	}
	query += ` ORDER BY posted_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]DeviceNotifyLogItem, 0, 32)
	for rows.Next() {
		var (
			id, accID         int64
			matchedInt        int
			postedAt, created time.Time
			it                DeviceNotifyLogItem
		)
		if err := rows.Scan(
			&id, &accID, &it.CallbackID, &it.DeviceID, &it.Source,
			&it.PackageName, &it.AppLabel, &it.Title, &it.Body, &it.Ticker, &it.Channel,
			&it.AmountHint, &matchedInt, &it.MatchStatus, &it.MatchKeyword, &it.MatchReason,
			&it.RawKey, &postedAt, &created,
		); err != nil {
			return nil, err
		}
		it.ID = strconv.FormatInt(id, 10)
		it.AccountID = strconv.FormatInt(accID, 10)
		it.Matched = matchedInt != 0
		it.PostedAt = postedAt.In(timezone.Location()).Format(time.RFC3339)
		it.CreatedAt = created.In(timezone.Location()).Format(time.RFC3339)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// ClearByAccount 清空指定监控设备的通知入库记录。
func (s *DeviceNotifyService) ClearByAccount(ctx context.Context, userID, accountID int64) (int64, error) {
	if err := s.ensureOwner(ctx, userID, accountID); err != nil {
		return 0, err
	}
	res, err := s.db.DB().ExecContext(
		ctx,
		`DELETE FROM device_notify_logs WHERE user_id = ? AND account_id = ?`,
		userID, accountID,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
