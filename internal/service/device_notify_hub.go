package service

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// DeviceNotifyEvent App 经心跳 WS 上报、再转发给 Console 的设备通知。
type DeviceNotifyEvent struct {
	Type        string `json:"type"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	CallbackID  string `json:"callback_id"`
	DeviceID    string `json:"device_id,omitempty"`
	PostedAt    int64  `json:"posted_at"`
	ReceivedAt  int64  `json:"received_at"`
	PackageName string `json:"package_name"`
	AppLabel    string `json:"app_label"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Ticker      string `json:"ticker,omitempty"`
	Channel     string `json:"channel"`
	AmountHint  string `json:"amount_hint,omitempty"`
	Matched     bool   `json:"matched"`
	MatchStatus string `json:"match_status,omitempty"`
	MatchReason string `json:"match_reason,omitempty"`
	RawKey      string `json:"raw_key"`
}

// HubConn Console 侧已订阅连接。
type HubConn struct {
	ws *websocket.Conn
	mu sync.Mutex
}

func (c *HubConn) WriteJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(8 * time.Second))
	return c.ws.WriteJSON(v)
}

func (c *HubConn) WritePing() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(8 * time.Second))
	return c.ws.WriteMessage(websocket.PingMessage, nil)
}

// DeviceNotifyHub 按商户 user_id 扇出设备通知到 Console WebSocket。
type DeviceNotifyHub struct {
	mu    sync.RWMutex
	users map[int64]map[*HubConn]struct{}
}

func NewDeviceNotifyHub() *DeviceNotifyHub {
	return &DeviceNotifyHub{users: make(map[int64]map[*HubConn]struct{})}
}

func (h *DeviceNotifyHub) Subscribe(userID int64, ws *websocket.Conn) *HubConn {
	if userID <= 0 || ws == nil {
		return nil
	}
	c := &HubConn{ws: ws}
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.users[userID]
	if set == nil {
		set = make(map[*HubConn]struct{})
		h.users[userID] = set
	}
	set[c] = struct{}{}
	return c
}

func (h *DeviceNotifyHub) Unsubscribe(userID int64, c *HubConn) {
	if c == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.users[userID]
	if set == nil {
		return
	}
	delete(set, c)
	if len(set) == 0 {
		delete(h.users, userID)
	}
}

func (h *DeviceNotifyHub) Publish(userID int64, ev DeviceNotifyEvent) {
	if userID <= 0 {
		return
	}
	if ev.Type == "" {
		ev.Type = "device_notify"
	}
	if ev.ReceivedAt <= 0 {
		ev.ReceivedAt = time.Now().UnixMilli()
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}

	h.mu.RLock()
	conns := make([]*HubConn, 0, 4)
	for c := range h.users[userID] {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	for _, c := range conns {
		c.mu.Lock()
		_ = c.ws.SetWriteDeadline(time.Now().Add(8 * time.Second))
		err := c.ws.WriteMessage(websocket.TextMessage, payload)
		c.mu.Unlock()
		if err != nil {
			h.Unsubscribe(userID, c)
			_ = c.ws.Close()
		}
	}
}
