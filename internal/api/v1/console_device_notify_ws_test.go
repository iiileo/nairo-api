package v1

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nairo/api_service/internal/config"
	"nairo/api_service/internal/console"
	"nairo/api_service/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestConsoleDeviceNotifyCheckOrigin(t *testing.T) {
	cases := []struct {
		name           string
		mode           string
		allowedOrigins string
		publicBaseURL  string
		origin         string
		host           string
		xfh            string
		want           bool
	}{
		{
			name:   "local allows any origin when whitelist empty",
			mode:   "local",
			origin: "http://localhost:3000",
			host:   "127.0.0.1:8088",
			want:   true,
		},
		{
			name:   "prod allows same host",
			mode:   "prod",
			origin: "https://pay.example.com",
			host:   "pay.example.com",
			want:   true,
		},
		{
			name:   "prod allows X-Forwarded-Host behind reverse proxy",
			mode:   "prod",
			origin: "https://pay.example.com",
			host:   "127.0.0.1:8088",
			xfh:    "pay.example.com",
			want:   true,
		},
		{
			name:          "prod allows PublicBaseURL host behind reverse proxy",
			mode:          "prod",
			publicBaseURL: "https://pay.example.com",
			origin:        "https://pay.example.com",
			host:          "127.0.0.1:8088",
			want:          true,
		},
		{
			name:           "wildcard allowed origin",
			mode:           "prod",
			allowedOrigins: "*",
			origin:         "https://other.example.com",
			host:           "pay.example.com",
			want:           true,
		},
		{
			name:   "prod rejects unrelated origin",
			mode:   "prod",
			origin: "https://evil.example.com",
			host:   "pay.example.com",
			want:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				Server: config.ServerConfig{
					Mode:           tc.mode,
					AllowedOrigins: tc.allowedOrigins,
				},
				Pay: config.PayConfig{
					PublicBaseURL: tc.publicBaseURL,
				},
			}
			h := NewConsoleDeviceNotifyHandler(nil, nil, cfg)
			up := h.wsUpgrader()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/console/device-notify/ws", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.xfh != "" {
				req.Header.Set("X-Forwarded-Host", tc.xfh)
			}
			if got := up.CheckOrigin(req); got != tc.want {
				t.Fatalf("CheckOrigin() = %v, want %v", got, tc.want)
			}
		})
	}
}

type memListener struct {
	ch     chan net.Conn
	closed chan struct{}
}

func newMemListener() *memListener {
	return &memListener{ch: make(chan net.Conn, 4), closed: make(chan struct{})}
}

func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}

func (l *memListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8088} }

func (l *memListener) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.ch <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	}
}

func TestConsoleDeviceNotifyWSConnectAndPublish(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		Server: config.ServerConfig{Mode: "prod"},
		Console: config.ConsoleConfig{
			JWTSecret:        "test-console-jwt-secret-123456",
			AccessTTLSeconds: 600,
		},
		Pay: config.PayConfig{
			PublicBaseURL: "https://pay.example.com",
		},
	}
	tm := console.NewTokenManager(cfg)
	hub := service.NewDeviceNotifyHub()
	h := NewConsoleDeviceNotifyHandler(tm, hub, cfg)

	r := gin.New()
	r.GET("/api/v1/console/device-notify/ws", h.DeviceNotifyWS)

	ln := newMemListener()
	srv := &http.Server{Handler: r}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		_ = srv.Close()
		_ = ln.Close()
	}()

	pair, err := tm.IssuePair(42)
	if err != nil {
		t.Fatalf("IssuePair: %v", err)
	}

	dialer := websocket.Dialer{NetDialContext: ln.DialContext}
	wsURL := "ws://127.0.0.1:8088/api/v1/console/device-notify/ws?token=" + pair.AccessToken
	hdr := http.Header{"Origin": []string{"https://pay.example.com"}}
	conn, _, err := dialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hello map[string]any
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("read hello: %v", err)
	}
	if hello["type"] != "hello" {
		t.Fatalf("expected hello, got %#v", hello)
	}

	// Ping / pong
	if err := conn.WriteJSON(map[string]string{"type": "ping"}); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	var pong map[string]any
	if err := conn.ReadJSON(&pong); err != nil {
		t.Fatalf("read pong: %v", err)
	}
	if pong["type"] != "pong" {
		t.Fatalf("expected pong, got %#v", pong)
	}

	// Hub publish（net.Pipe 无缓冲，需并发写入）
	go hub.Publish(42, service.DeviceNotifyEvent{
		AccountName: "测试机",
		Title:       "微信支付",
		Body:        "微信支付收款1.00元",
		Channel:     "wechat",
		AmountHint:  "1.00",
		Matched:     true,
		RawKey:      "k1",
	})
	var ev service.DeviceNotifyEvent
	if err := conn.ReadJSON(&ev); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if ev.Type != "device_notify" || ev.AmountHint != "1.00" || !ev.Matched {
		t.Fatalf("unexpected event: %#v", ev)
	}
}
