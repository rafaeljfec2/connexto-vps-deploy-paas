package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/repository"
	"github.com/paasdeploy/backend/internal/requestctx"
)

type fakeWebhookPayloadRepo struct {
	findAllCalls        int
	findAllForUserCalls int
	lastUserID          string
	adminPayloads       []repository.WebhookPayloadResult
	userPayloads        map[string][]repository.WebhookPayloadResult
}

func (f *fakeWebhookPayloadRepo) FindAll(_ context.Context, filter repository.WebhookPayloadFilter) ([]repository.WebhookPayloadResult, int, error) {
	f.findAllCalls++
	_ = filter
	return f.adminPayloads, len(f.adminPayloads), nil
}

func (f *fakeWebhookPayloadRepo) FindAllForUser(_ context.Context, userID string, filter repository.WebhookPayloadFilter) ([]repository.WebhookPayloadResult, int, error) {
	f.findAllForUserCalls++
	f.lastUserID = userID
	_ = filter
	if f.userPayloads == nil {
		return nil, 0, nil
	}
	rows := f.userPayloads[userID]
	return rows, len(rows), nil
}

func TestListWebhookPayloads_AdminUsesGlobalQuery(t *testing.T) {
	repo := &fakeWebhookPayloadRepo{
		adminPayloads: []repository.WebhookPayloadResult{
			{ID: "p1", DeliveryID: "d1", EventType: "push", Provider: "github", Outcome: "received"},
		},
	}
	h := NewAuditHandler(nil, repo)

	app := fiber.New()
	app.Get("/audit/webhook-payloads", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "admin-1", Role: domain.RoleAdmin})
		return h.ListWebhookPayloads(c)
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/audit/webhook-payloads", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if repo.findAllCalls != 1 || repo.findAllForUserCalls != 0 {
		t.Fatalf("admin should call FindAll only, got all=%d forUser=%d", repo.findAllCalls, repo.findAllForUserCalls)
	}
}

func TestListWebhookPayloads_MemberScopedToUser(t *testing.T) {
	repo := &fakeWebhookPayloadRepo{
		userPayloads: map[string][]repository.WebhookPayloadResult{
			"user-a": {{ID: "a1", DeliveryID: "da", EventType: "push", Provider: "github", Outcome: "received"}},
			"user-b": {{ID: "b1", DeliveryID: "db", EventType: "push", Provider: "github", Outcome: "received"}},
		},
	}
	h := NewAuditHandler(nil, repo)

	app := fiber.New()
	app.Get("/audit/webhook-payloads", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-a", Role: domain.RoleMember})
		return h.ListWebhookPayloads(c)
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/audit/webhook-payloads", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if repo.findAllForUserCalls != 1 || repo.lastUserID != "user-a" {
		t.Fatalf("expected scoped query for user-a, got user=%q calls=%d", repo.lastUserID, repo.findAllForUserCalls)
	}

	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Payloads []struct {
				ID string `json:"id"`
			} `json:"payloads"`
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Success || body.Data.Total != 1 || len(body.Data.Payloads) != 1 || body.Data.Payloads[0].ID != "a1" {
		t.Fatalf("unexpected payload set: %+v", body)
	}
}

func TestListWebhookPayloads_MemberDoesNotUseGlobalFindAll(t *testing.T) {
	repo := &fakeWebhookPayloadRepo{
		adminPayloads: []repository.WebhookPayloadResult{
			{ID: "secret", DeliveryID: "d-global"},
		},
		userPayloads: map[string][]repository.WebhookPayloadResult{
			"user-a": {},
		},
	}
	h := NewAuditHandler(nil, repo)

	app := fiber.New()
	app.Get("/audit/webhook-payloads", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-a", Role: domain.RoleMember})
		return h.ListWebhookPayloads(c)
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/audit/webhook-payloads?limit=10&offset=0", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if repo.findAllCalls != 0 {
		t.Fatal("member must not invoke global FindAll")
	}
}
