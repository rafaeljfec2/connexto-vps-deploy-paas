package handler

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/valyala/fasthttp"
)

const (
	sseEventBufferSize       = 100
	sseClientBufferSize      = 100
	defaultKeepAliveInterval = 15 * time.Second
)

type SSEHealthStatus struct {
	Status    string `json:"status"`
	Health    string `json:"health"`
	StartedAt string `json:"startedAt,omitempty"`
	Uptime    string `json:"uptime,omitempty"`
}

type SSEContainerStats struct {
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryUsage   int64   `json:"memoryUsage"`
	MemoryLimit   int64   `json:"memoryLimit"`
	MemoryPercent float64 `json:"memoryPercent"`
	NetworkRx     int64   `json:"networkRx"`
	NetworkTx     int64   `json:"networkTx"`
	PIDs          int     `json:"pids"`
}

type SSESystemStats struct {
	SystemInfo    interface{} `json:"systemInfo"`
	SystemMetrics interface{} `json:"systemMetrics"`
}

type SSEEvent struct {
	Type          string             `json:"type"`
	DeployID      string             `json:"deployId,omitempty"`
	AppID         string             `json:"appId,omitempty"`
	ServerID      string             `json:"serverId,omitempty"`
	Step          string             `json:"step,omitempty"`
	Status        string             `json:"status,omitempty"`
	Message       string             `json:"message,omitempty"`
	CommitSHA     string             `json:"commitSha,omitempty"`
	CommitMessage string             `json:"commitMessage,omitempty"`
	CreatedAt     string             `json:"createdAt,omitempty"`
	Health        *SSEHealthStatus   `json:"health,omitempty"`
	Stats         *SSEContainerStats `json:"stats,omitempty"`
	SystemStats   *SSESystemStats    `json:"systemStats,omitempty"`
	Resource      string             `json:"resource,omitempty"`
	Timestamp     time.Time          `json:"timestamp"`
}

type SSEHandler struct {
	clients           map[string]chan SSEEvent
	mu                sync.RWMutex
	eventBuf          []SSEEvent
	bufSize           int
	bufMu             sync.RWMutex
	logger            *slog.Logger
	keepAliveInterval time.Duration
}

func NewSSEHandler(logger *slog.Logger) *SSEHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SSEHandler{
		clients:           make(map[string]chan SSEEvent),
		eventBuf:          make([]SSEEvent, 0, sseEventBufferSize),
		bufSize:           sseEventBufferSize,
		logger:            logger,
		keepAliveInterval: defaultKeepAliveInterval,
	}
}

func (h *SSEHandler) Register(app fiber.Router) {
	app.Get("/events/deploys", h.Stream)
}

func (h *SSEHandler) Stream(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	// Disable proxy buffering (nginx-compatible). HTTP/2 forbids
	// Transfer-Encoding: chunked (RFC 7540 §8.1.2.2), and fasthttp handles
	// chunking transparently for HTTP/1.1, so we no longer set that header.
	c.Set("X-Accel-Buffering", "no")

	clientID := uuid.New().String()
	eventChan := h.subscribe(clientID)
	keepAlive := h.keepAliveInterval

	c.Context().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		defer h.unsubscribe(clientID)

		h.sendRecentEvents(w)

		ticker := time.NewTicker(keepAlive)
		defer ticker.Stop()

		for {
			select {
			case event, ok := <-eventChan:
				if !ok {
					return
				}
				if !writeSSEEvent(w, event) {
					return
				}
			case <-ticker.C:
				if !writeKeepAlive(w) {
					return
				}
			}
		}
	}))

	return nil
}

func writeSSEEvent(w *bufio.Writer, event SSEEvent) bool {
	data, err := json.Marshal(event)
	if err != nil {
		return true
	}
	if _, err := fmt.Fprintf(w, "event: %s\n", sseEventName(event.Type)); err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return false
	}
	return w.Flush() == nil
}

func writeKeepAlive(w *bufio.Writer) bool {
	if _, err := w.WriteString(": keepalive\n\n"); err != nil {
		return false
	}
	return w.Flush() == nil
}

func (h *SSEHandler) subscribe(clientID string) <-chan SSEEvent {
	h.mu.Lock()
	defer h.mu.Unlock()

	ch := make(chan SSEEvent, sseClientBufferSize)
	h.clients[clientID] = ch
	return ch
}

func (h *SSEHandler) unsubscribe(clientID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if ch, ok := h.clients[clientID]; ok {
		close(ch)
		delete(h.clients, clientID)
	}
}

func (h *SSEHandler) Emit(event SSEEvent) {
	event.Timestamp = time.Now().UTC()

	h.bufMu.Lock()
	if len(h.eventBuf) >= h.bufSize {
		h.eventBuf = h.eventBuf[1:]
	}
	h.eventBuf = append(h.eventBuf, event)
	h.bufMu.Unlock()

	h.mu.RLock()
	defer h.mu.RUnlock()

	for clientID, ch := range h.clients {
		select {
		case ch <- event:
		default:
			// Backpressure: client buffer is full. We deliberately do NOT log
			// event.Message because deploy LOG events may carry sensitive
			// values (env vars, tokens). See flowdeploy-security.mdc §11.
			h.logger.Warn("sse client buffer full, dropping event",
				"clientID", clientID,
				"type", event.Type,
				"deployID", event.DeployID,
				"appID", event.AppID,
				"serverID", event.ServerID,
			)
		}
	}
}

func (h *SSEHandler) sendRecentEvents(w *bufio.Writer) {
	h.bufMu.RLock()
	events := make([]SSEEvent, len(h.eventBuf))
	copy(events, h.eventBuf)
	h.bufMu.RUnlock()

	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}

		fmt.Fprintf(w, "event: %s\n", sseEventName(event.Type))
		fmt.Fprintf(w, "data: %s\n\n", data)
	}
	w.Flush()
}

func sseEventName(eventType string) string {
	switch eventType {
	case "LOG":
		return "log"
	case "HEALTH":
		return "health"
	case "STATS":
		return "stats"
	case "SYSTEM_STATS":
		return "system_stats"
	case "SERVER_STATS":
		return "server_stats"
	case "INVALIDATE":
		return "invalidate"
	case "PROVISION_STEP", "PROVISION_LOG", "PROVISION_COMPLETED", "PROVISION_FAILED":
		return "provision"
	case "AGENT_UPDATE_STEP":
		return "agent_update"
	default:
		return "deploy"
	}
}

func (h *SSEHandler) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
