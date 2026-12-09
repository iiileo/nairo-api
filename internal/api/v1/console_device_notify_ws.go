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

	// 服务端定时发 WS Ping，兼容反向代理空闲超时，并检测死连接
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := sub.WritePing(); err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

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

func normalizeOrigin(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func stripDefaultPort(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if strings.HasSuffix(host, ":80") {
		return strings.TrimSuffix(host, ":80")
	}
	if strings.HasSuffix(host, ":443") {
		return strings.TrimSuffix(host, ":443")
	}
	return host
}

func (h *ConsoleDeviceNotifyHandler) wsUpgrader() websocket.Upgrader {
	allowed := map[string]struct{}{}
	allowAll := false
	if h.cfg != nil {
		for _, o := range strings.Split(h.cfg.Server.AllowedOrigins, ",") {
			o = normalizeOrigin(o)
			if o == "" {
				continue
			}
			if o == "*" {
				allowAll = true
				continue
			}
			allowed[o] = struct{}{}
		}
	}
	isProd := h.cfg != nil && (strings.EqualFold(strings.TrimSpace(h.cfg.Server.Mode), "prod") ||
		strings.EqualFold(strings.TrimSpace(h.cfg.Server.Mode), "production"))

	var publicHost string
	if h.cfg != nil && strings.TrimSpace(h.cfg.Pay.PublicBaseURL) != "" {
		if pu, err := url.Parse(strings.TrimSpace(h.cfg.Pay.PublicBaseURL)); err == nil && pu.Host != "" {
			publicHost = stripDefaultPort(pu.Host)
		}
	}

	return websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			origin := normalizeOrigin(r.Header.Get("Origin"))
			if origin == "" || allowAll {
				return true
			}
			if len(allowed) > 0 {
				_, ok := allowed[origin]
				return ok
			}
			// 非生产环境未配置白名单时放宽（兼容 Vite 本地开发代理/端口差异）
			if !isProd {
				return true
			}
			// 生产环境未配置白名单时：允许与 Host / X-Forwarded-Host / PublicBaseURL 同源
			u, err := url.Parse(origin)
			if err != nil || u.Host == "" {
				return false
			}
			originHost := stripDefaultPort(u.Host)
			if originHost == stripDefaultPort(r.Host) {
				return true
			}
			if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
				first := strings.TrimSpace(strings.Split(xfh, ",")[0])
				if originHost == stripDefaultPort(first) {
					return true
				}
			}
			if publicHost != "" && originHost == publicHost {
				return true
			}
			return false
		},
	}
}
