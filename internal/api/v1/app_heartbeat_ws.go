package v1

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"nairo/api_service/internal/service"

	"github.com/gin-gonic/gin"
)

type wsHeartbeatMsg struct {
	Type       string `json:"type"`
	CallbackID string `json:"callback_id"`
	T          int64  `json:"t"`
	Nonce      string `json:"nonce"`
	Sign       string `json:"sign"`
	ConnType   string `json:"conn_type"`
	ConfigVer  string `json:"config_ver"`
	DeviceID   string `json:"device_id"`

	// type=notify 时附带的通知原文
	PackageName string `json:"package_name"`
	AppLabel    string `json:"app_label"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Ticker      string `json:"ticker"`
	PostedAt    int64  `json:"posted_at"`
	Channel     string `json:"channel"`
	AmountHint  string `json:"amount_hint"`
	Matched     bool   `json:"matched"`
	MatchStatus string `json:"match_status"`
	MatchReason string `json:"match_reason"`
	RawKey      string `json:"raw_key"`
}

// HeartbeatWS：App WebSocket 心跳，并接收 type=notify 实时转发到 Console。
func (h *AppPushHandler) HeartbeatWS(c *gin.Context) {
	up := h.wsUpgrader()
	conn, err := up.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	wsIdle := service.AppOnlineWindow + 10*time.Second
	_ = conn.SetReadDeadline(time.Now().Add(wsIdle))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(wsIdle))
		return nil
	})

	authed := false
	callbackID := ""
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(wsIdle))

		var msg wsHeartbeatMsg
		if err := json.Unmarshal(raw, &msg); err != nil {
			_ = conn.WriteJSON(gin.H{"ok": false, "error": "invalid_body"})
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(msg.Type))
		switch typ {
		case "", "auth", "heartbeat", "ping":
			if msg.ConnType == "" {
				msg.ConnType = "ws"
			}
			acc, err := h.acct.TouchHeartbeat(c.Request.Context(), service.AppHeartbeatInput{
				CallbackID: msg.CallbackID,
				T:          msg.T,
				Nonce:      msg.Nonce,
				Sign:       msg.Sign,
				ConnType:   msg.ConnType,
				DeviceID:   msg.DeviceID,
			})
			if err != nil {
				_ = conn.WriteJSON(gin.H{"ok": false, "error": heartbeatErrCode(err)})
				if !authed {
					return
				}
				continue
			}
			authed = true
			callbackID = msg.CallbackID
			_ = conn.WriteJSON(h.heartbeatBody(c, acc, msg.ConfigVer, gin.H{
				"type":        "pong",
				"callback_id": callbackID,
				"conn_type":   "ws",
			}))
		case "notify":
			if msg.ConnType == "" {
				msg.ConnType = "ws"
			}
			acc, err := h.acct.TouchHeartbeat(c.Request.Context(), service.AppHeartbeatInput{
				CallbackID: msg.CallbackID,
				T:          msg.T,
				Nonce:      msg.Nonce,
				Sign:       msg.Sign,
				ConnType:   msg.ConnType,
				DeviceID:   msg.DeviceID,
			})
			if err != nil {
				_ = conn.WriteJSON(gin.H{"ok": false, "type": "notify_ack", "error": heartbeatErrCode(err)})
				if !authed {
					return
				}
				continue
			}
			authed = true
			callbackID = msg.CallbackID

			title := strings.TrimSpace(msg.Title)
			body := strings.TrimSpace(msg.Body)
			ticker := strings.TrimSpace(msg.Ticker)
			// 空标题+空正文（ticker 也空）不转发
			if title == "" && body == "" && ticker == "" {
				_ = conn.WriteJSON(gin.H{"ok": true, "type": "notify_ack", "skipped": "empty"})
				continue
			}
			if h.hub != nil {
				postedAt := msg.PostedAt
				if postedAt <= 0 {
					postedAt = time.Now().UnixMilli()
				}
				h.hub.Publish(acc.UserID, service.DeviceNotifyEvent{
					Type:        "device_notify",
					AccountID:   strconv.FormatInt(acc.ID, 10),
					AccountName: acc.Name,
					CallbackID:  acc.CallbackID,
					DeviceID:    strings.TrimSpace(msg.DeviceID),
					PostedAt:    postedAt,
					ReceivedAt:  time.Now().UnixMilli(),
					PackageName: strings.TrimSpace(msg.PackageName),
					AppLabel:    strings.TrimSpace(msg.AppLabel),
					Title:       title,
					Body:        body,
					Ticker:      ticker,
					Channel:     strings.TrimSpace(msg.Channel),
					AmountHint:  strings.TrimSpace(msg.AmountHint),
					Matched:     msg.Matched,
					MatchStatus: strings.TrimSpace(msg.MatchStatus),
					MatchReason: strings.TrimSpace(msg.MatchReason),
					RawKey:      strings.TrimSpace(msg.RawKey),
				})
			}
			_ = conn.WriteJSON(gin.H{"ok": true, "type": "notify_ack", "callback_id": callbackID})
		default:
			_ = conn.WriteJSON(gin.H{"ok": false, "error": "unknown_type"})
		}
	}
}

func heartbeatErrCode(err error) string {
	switch {
	case errors.Is(err, service.ErrBoundElsewhere):
		return "bound_elsewhere"
	case errors.Is(err, service.ErrUnauthorized):
		return "bad_sign"
	case errors.Is(err, service.ErrNotFound):
		return "not_found"
	default:
		return "invalid_request"
	}
}
