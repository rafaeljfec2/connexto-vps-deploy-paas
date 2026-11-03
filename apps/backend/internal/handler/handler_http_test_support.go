package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/middleware"
	"github.com/paasdeploy/backend/internal/response"
)

func handlerTestFiberApp() *fiber.App {
	return fiber.New(fiber.Config{
		ErrorHandler: handlerTestErrorHandler,
	})
}

func handlerTestErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	errCode := response.ErrCodeInternal
	message := "internal server error"

	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
		message = e.Message

		switch code {
		case fiber.StatusBadRequest:
			errCode = response.ErrCodeInvalidPayload
		case fiber.StatusUnauthorized:
			errCode = response.ErrCodeUnauthorized
		case fiber.StatusForbidden:
			errCode = response.ErrCodeForbidden
		case fiber.StatusNotFound:
			errCode = response.ErrCodeNotFound
		case fiber.StatusConflict:
			errCode = response.ErrCodeConflict
		case fiber.StatusTooManyRequests:
			errCode = response.ErrCodeRateLimited
		}
	}

	traceID := middleware.GetTraceID(c)
	return c.Status(code).JSON(response.Envelope{
		Success: false,
		Data:    nil,
		Error: &response.ErrorInfo{
			Code:    errCode,
			Message: message,
		},
		Meta: response.Meta{
			TraceID: traceID,
		},
	})
}

func assertHTTPErrorEnvelope(t *testing.T, resp *http.Response, wantStatus int, wantCode response.ErrorCode) {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status: got %d want %d body=%q", resp.StatusCode, wantStatus, string(body))
	}
	var envelope response.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if envelope.Success {
		t.Fatal("expected success=false")
	}
	if envelope.Error == nil {
		t.Fatal("expected error object in envelope")
	}
	if envelope.Error.Code != wantCode {
		t.Fatalf("error code: got %q want %q message=%q", envelope.Error.Code, wantCode, envelope.Error.Message)
	}
}

func assertHTTPSuccessEnvelope(t *testing.T, resp *http.Response) {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status: got %d want 200 body=%q", resp.StatusCode, string(body))
	}
	var envelope response.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if !envelope.Success {
		t.Fatalf("expected success=true envelope=%+v", envelope)
	}
}
