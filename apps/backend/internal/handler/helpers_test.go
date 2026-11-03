package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/requestctx"
)

func TestRequireAdminForLocal_MemberDeniedOnControlPlane(t *testing.T) {
	app := fiber.New()
	app.Get("/local", func(c *fiber.Ctx) error {
		if err := RequireAdminForLocal(c, ""); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/local", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("expected 403 without user, got %d", resp.StatusCode)
	}
}

func TestRequireAdminForLocal_MemberDeniedWithUser(t *testing.T) {
	app := fiber.New()
	app.Get("/local", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "u1", Role: domain.RoleMember})
		if err := RequireAdminForLocal(c, ""); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/local", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("expected 403 for member, got %d", resp.StatusCode)
	}
}

func TestRequireAdminForLocal_AdminAllowed(t *testing.T) {
	app := fiber.New()
	app.Get("/local", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "a1", Role: domain.RoleAdmin})
		if err := RequireAdminForLocal(c, ""); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/local", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200 for admin, got %d", resp.StatusCode)
	}
}

func TestRequireAdminForLocal_RemoteServerSkipsAdminCheck(t *testing.T) {
	app := fiber.New()
	app.Get("/remote", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "u1", Role: domain.RoleMember})
		if err := RequireAdminForLocal(c, "srv-1"); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/remote", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200 for remote serverId, got %d", resp.StatusCode)
	}
}
