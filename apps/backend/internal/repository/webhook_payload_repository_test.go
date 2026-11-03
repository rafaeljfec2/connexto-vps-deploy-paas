package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestFindAllForUser_ScopesByAppRepository(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewPostgresWebhookPayloadRepository(db)
	userID := "user-a"

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM webhook_payloads wp WHERE").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery("SELECT wp.id, wp.delivery_id").
		WithArgs(userID, 25, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "delivery_id", "event_type", "provider", "payload", "outcome", "error_message", "created_at",
		}).AddRow(
			"id-1", "delivery-1", "push", "github", []byte(`{"repository":{"full_name":"owner/a"}}`), "received", nil, time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC),
		))

	results, total, err := repo.FindAllForUser(context.Background(), userID, WebhookPayloadFilter{Limit: 25, Offset: 0})
	if err != nil {
		t.Fatalf("FindAllForUser: %v", err)
	}
	if total != 1 || len(results) != 1 || results[0].DeliveryID != "delivery-1" {
		t.Fatalf("unexpected results: total=%d len=%d", total, len(results))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
