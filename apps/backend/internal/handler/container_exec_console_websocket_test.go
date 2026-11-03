package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/requestctx"
)

func websocketUpgradeHeaders() http.Header {
	h := make(http.Header)
	h.Set("Connection", "Upgrade")
	h.Set("Upgrade", "websocket")
	h.Set("Sec-WebSocket-Version", "13")
	h.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	return h
}

func startConsoleTestServer(t *testing.T, execH *ContainerExecHandler, user *domain.User) (baseURL string, cleanup func()) {
	t.Helper()
	app := handlerTestFiberApp()
	app.Use(func(c *fiber.Ctx) error {
		if user != nil {
			requestctx.SetUserInContext(c, user)
		}
		return c.Next()
	})
	execH.Register(app)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		if serveErr := app.Listener(ln); serveErr != nil && !strings.Contains(serveErr.Error(), "closed") {
			t.Errorf("listener: %v", serveErr)
		}
	}()
	return "http://" + ln.Addr().String(), func() { _ = ln.Close() }
}

func TestContainerConsoleWebSocket_UnauthenticatedRejected(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	execH := NewContainerExecHandler(ContainerExecHandlerConfig{
		ServerRepo: logsServerRepo{host: "10.0.0.8"},
		AppRepo:    newRemoteOwnershipFixture().appRepo(),
		AgentPort:  50052,
		Logger:     logger,
	})

	app := handlerTestFiberApp()
	app.Get(APIPrefix+"/containers/:id/console", execH.requireAuthForWebSocket, func(c *fiber.Ctx) error {
		return fiber.ErrUpgradeRequired
	})

	path := APIPrefix + "/containers/cid-owned/console?serverId=srv-1"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header = websocketUpgradeHeaders()

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 401, got %d body=%q", resp.StatusCode, string(body))
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["error"] != "authentication required" {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestContainerConsoleWebSocket_ForeignContainerDeniedBeforeExec(t *testing.T) {
	fix := newRemoteOwnershipFixture()
	agent := newRecordingRemoteAgent(defaultOwnershipContainers())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	execH := NewContainerExecHandler(ContainerExecHandlerConfig{
		ServerRepo: logsServerRepo{host: "10.0.0.8"},
		AppRepo:    fix.appRepo(),
		AgentPort:  50052,
		Logger:     logger,
	})
	execH.remoteAgent = agent

	httpBase, cleanup := startConsoleTestServer(t, execH, fix.userA)
	defer cleanup()

	wsURL := "ws" + strings.TrimPrefix(httpBase, "http") + APIPrefix +
		"/containers/cid-foreign/console?serverId=" + fix.serverID + "&shell=/bin/sh"

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v httpStatus=%v", err, resp)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(msg), "access denied") {
		t.Fatalf("expected denial message, got %q", string(msg))
	}
	if agent.ExecContainerCalls != 0 {
		t.Fatalf("ExecContainer must not run, calls=%d", agent.ExecContainerCalls)
	}
}

func TestContainerConsoleWebSocket_OwnedContainerOpensExecStream(t *testing.T) {
	fix := newRemoteOwnershipFixture()
	agent := newRecordingRemoteAgent(defaultOwnershipContainers())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	execH := NewContainerExecHandler(ContainerExecHandlerConfig{
		ServerRepo: logsServerRepo{host: "10.0.0.8"},
		AppRepo:    fix.appRepo(),
		AgentPort:  50052,
		Logger:     logger,
	})
	execH.remoteAgent = agent

	httpBase, cleanup := startConsoleTestServer(t, execH, fix.userA)
	defer cleanup()

	wsURL := "ws" + strings.TrimPrefix(httpBase, "http") + APIPrefix +
		"/containers/cid-owned/console?serverId=" + fix.serverID + "&shell=/bin/sh"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(msg), "failed to connect to remote agent") {
		t.Fatalf("expected stub exec failure message, got %q", string(msg))
	}
	if agent.ExecContainerCalls != 1 {
		t.Fatalf("expected ExecContainer once after auth, got %d", agent.ExecContainerCalls)
	}
}
