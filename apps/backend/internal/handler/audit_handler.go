package handler

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/middleware"
	"github.com/paasdeploy/backend/internal/repository"
	"github.com/paasdeploy/backend/internal/response"
	"github.com/paasdeploy/backend/internal/service"
)

type AuditHandler struct {
	auditService       *service.AuditService
	webhookPayloadRepo WebhookPayloadRepository
}

// WebhookPayloadRepository lists persisted webhook delivery metadata.
type WebhookPayloadRepository interface {
	FindAll(ctx context.Context, filter repository.WebhookPayloadFilter) ([]repository.WebhookPayloadResult, int, error)
	FindAllForUser(ctx context.Context, userID string, filter repository.WebhookPayloadFilter) ([]repository.WebhookPayloadResult, int, error)
}

func NewAuditHandler(auditService *service.AuditService, webhookPayloadRepo WebhookPayloadRepository) *AuditHandler {
	return &AuditHandler{
		auditService:       auditService,
		webhookPayloadRepo: webhookPayloadRepo,
	}
}

func (h *AuditHandler) Register(router fiber.Router) {
	audit := router.Group("/audit")
	audit.Get("/logs", h.ListLogs)
	audit.Get("/webhook-payloads", h.ListWebhookPayloads)
	audit.Post("/cleanup", middleware.RequireScope(domain.ScopeAdmin), h.Cleanup)
}

type AuditLogResponse struct {
	ID           string      `json:"id"`
	EventType    string      `json:"eventType"`
	ResourceType string      `json:"resourceType"`
	ResourceID   *string     `json:"resourceId,omitempty"`
	ResourceName *string     `json:"resourceName,omitempty"`
	UserID       *string     `json:"userId,omitempty"`
	UserName     *string     `json:"userName,omitempty"`
	ActorType    string      `json:"actorType"`
	ActorID      *string     `json:"actorId,omitempty"`
	Details      interface{} `json:"details,omitempty"`
	IPAddress    *string     `json:"ipAddress,omitempty"`
	CreatedAt    time.Time   `json:"createdAt"`
}

type AuditLogsResponse struct {
	Logs   []AuditLogResponse `json:"logs"`
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

func (h *AuditHandler) ListLogs(c *fiber.Ctx) error {
	user := GetUserFromContext(c)
	if user == nil {
		return response.Unauthorized(c, MsgNotAuthenticated)
	}

	filter := buildAuditFilter(c)
	filter.UserID = &user.ID

	logs, total, err := h.auditService.Query(filter)
	if err != nil {
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to fetch audit logs")
	}

	result := toAuditLogResponses(logs)

	return response.OK(c, AuditLogsResponse{
		Logs:   result,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

type WebhookPayloadResponse struct {
	ID           string  `json:"id"`
	DeliveryID   string  `json:"deliveryId"`
	EventType    string  `json:"eventType"`
	Provider     string  `json:"provider"`
	Outcome      string  `json:"outcome"`
	ErrorMessage *string `json:"errorMessage,omitempty"`
	CreatedAt    string  `json:"createdAt"`
}

type WebhookPayloadsResponse struct {
	Payloads []WebhookPayloadResponse `json:"payloads"`
	Total    int                      `json:"total"`
	Limit    int                      `json:"limit"`
	Offset   int                      `json:"offset"`
}

func (h *AuditHandler) ListWebhookPayloads(c *fiber.Ctx) error {
	user := GetUserFromContext(c)
	if user == nil {
		return response.Unauthorized(c, MsgNotAuthenticated)
	}

	limit := c.QueryInt("limit", 25)
	offset := c.QueryInt("offset", 0)
	filter := repository.WebhookPayloadFilter{Limit: limit, Offset: offset}

	var (
		payloads []repository.WebhookPayloadResult
		total    int
		err      error
	)
	if user.IsAdmin() {
		payloads, total, err = h.webhookPayloadRepo.FindAll(c.Context(), filter)
	} else {
		payloads, total, err = h.webhookPayloadRepo.FindAllForUser(c.Context(), user.ID, filter)
	}
	if err != nil {
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to fetch webhook payloads")
	}

	result := make([]WebhookPayloadResponse, len(payloads))
	for i, p := range payloads {
		result[i] = WebhookPayloadResponse{
			ID:           p.ID,
			DeliveryID:   p.DeliveryID,
			EventType:    p.EventType,
			Provider:     p.Provider,
			Outcome:      p.Outcome,
			ErrorMessage: p.ErrorMessage,
			CreatedAt:    p.CreatedAt,
		}
	}

	return response.OK(c, WebhookPayloadsResponse{
		Payloads: result,
		Total:    total,
		Limit:    limit,
		Offset:   offset,
	})
}

func buildAuditFilter(c *fiber.Ctx) domain.AuditLogFilter {
	filter := domain.AuditLogFilter{
		Limit:  c.QueryInt("limit", 50),
		Offset: c.QueryInt("offset", 0),
	}

	if eventType := c.Query("eventType"); eventType != "" {
		et := domain.EventType(eventType)
		filter.EventType = &et
	}

	if resourceType := c.Query("resourceType"); resourceType != "" {
		rt := domain.ResourceType(resourceType)
		filter.ResourceType = &rt
	}

	if resourceID := c.Query("resourceId"); resourceID != "" {
		filter.ResourceID = &resourceID
	}

	if userID := c.Query("userId"); userID != "" {
		filter.UserID = &userID
	}

	if startDate := parseQueryTime(c, "startDate"); startDate != nil {
		filter.StartDate = startDate
	}

	if endDate := parseQueryTime(c, "endDate"); endDate != nil {
		filter.EndDate = endDate
	}

	return filter
}

func parseQueryTime(c *fiber.Ctx, key string) *time.Time {
	value := c.Query(key)
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func toAuditLogResponses(logs []domain.AuditLog) []AuditLogResponse {
	result := make([]AuditLogResponse, len(logs))
	for i, log := range logs {
		result[i] = AuditLogResponse{
			ID:           log.ID,
			EventType:    string(log.EventType),
			ResourceType: string(log.ResourceType),
			ResourceID:   log.ResourceID,
			ResourceName: log.ResourceName,
			UserID:       log.UserID,
			UserName:     log.UserName,
			ActorType:    string(log.ActorType),
			ActorID:      log.ActorID,
			IPAddress:    log.IPAddress,
			CreatedAt:    log.CreatedAt,
		}

		if len(log.Details) > 0 {
			var details interface{}
			if err := json.Unmarshal(log.Details, &details); err == nil {
				result[i].Details = details
			}
		}
	}
	return result
}

type CleanupRequest struct {
	RetentionDays int `json:"retentionDays"`
}

type CleanupResponse struct {
	DeletedCount int64 `json:"deletedCount"`
}

func (h *AuditHandler) Cleanup(c *fiber.Ctx) error {
	user := GetUserFromContext(c)
	if user == nil {
		return response.Unauthorized(c, MsgNotAuthenticated)
	}

	var req CleanupRequest
	if err := c.BodyParser(&req); err != nil {
		req.RetentionDays = 30
	}

	if req.RetentionDays <= 0 {
		req.RetentionDays = 30
	}

	deleted, err := h.auditService.Cleanup(req.RetentionDays)
	if err != nil {
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to cleanup audit logs")
	}

	return response.OK(c, CleanupResponse{DeletedCount: deleted})
}
