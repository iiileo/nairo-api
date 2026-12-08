package v1

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"nairo/api_service/internal/config"
	"nairo/api_service/internal/console"
	"nairo/api_service/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type ConsoleDeviceNotifyHandler struct {
	tm  *console.TokenManager
	hub *service.DeviceNotifyHub
	cfg *config.Config
}

func NewConsoleDeviceNotifyHandler(
	tm *console.TokenManager,
	hub *service.DeviceNotifyHub,
	cfg *config.Config,
) *ConsoleDeviceNotifyHandler {
	return &ConsoleDeviceNotifyHandler{tm: tm, hub: hub, cfg: cfg}
}

// DeviceNotifyWS Console 订阅扫码设备实时通知。
// 鉴权：Authorization Bearer，或 query token / access_token（浏览器 WS 无法带 Header 时用）。
func (h *ConsoleDeviceNotifyHandler) DeviceNotifyWS(c *gin.Context) {
	token := bearerOrQueryToken(c)
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	claims, err := h.tm.ParseAccess(token)
	if err != nil || claims == nil || claims.UserID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	up := h.wsUpgrader()
	conn, err := up.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub := h.hub.Subscribe(claims.UserID, conn)
	if sub == nil {
		return
	}
	defer h.hub.Unsubscribe(claims.UserID, sub)

	_ = sub.WriteJSON(gin.H{
		"type":    "hello",
		"ok":      true,
		"user_id": claims.UserID,
	})

	idle := 90 * time.Second
	_ = conn.SetReadDeadline(time.Now().Add(idle))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(idle))
		return nil
	})

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(idle))
		// 浏览器可发 {"type":"ping"} 保活
		if strings.Contains(strings.ToLower(string(raw)), `"ping"`) {
			_ = sub.WriteJSON(gin.H{"type": "pong", "ok": true})
		}
	}
}

func bearerOrQueryToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if t := strings.TrimSpace(c.Query("token")); t != "" {
		return t
	}
	return strings.TrimSpace(c.Query("access_token"))
}

func (h *ConsoleDeviceNotifyHandler) wsUpgrader() websocket.Upgrader {
	allowed := map[string]struct{}{}
	if h.cfg != nil {
		for _, o := range strings.Split(h.cfg.Server.AllowedOrigins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				allowed[o] = struct{}{}
			}
		}
	}
	return websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				return true
			}
			if len(allowed) > 0 {
				_, ok := allowed[origin]
				return ok
			}
			// 未配置白名单时允许同源（console SPA 与 API 同域）
			u, err := url.Parse(origin)
			if err != nil {
				return false
			}
			return strings.EqualFold(u.Host, r.Host)
		},
	}
}
