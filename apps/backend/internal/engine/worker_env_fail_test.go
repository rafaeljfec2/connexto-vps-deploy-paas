package engine

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/paasdeploy/backend/internal/domain"
)

// failingEnvVarRepo simulates an environment-variable repository outage so
// the worker's fail-closed behavior can be exercised end to end.
type failingEnvVarRepo struct{}

func (f *failingEnvVarRepo) FindByAppID(string) ([]domain.EnvVar, error) {
	return nil, errors.New("db connection lost")
}
func (f *failingEnvVarRepo) FindByAppIDAndKey(string, string) (*domain.EnvVar, error) {
	return nil, domain.ErrNotFound
}
func (f *failingEnvVarRepo) Create(string, domain.CreateEnvVarInput) (*domain.EnvVar, error) {
	return nil, nil
}
func (f *failingEnvVarRepo) Update(string, domain.UpdateEnvVarInput) (*domain.EnvVar, error) {
	return nil, nil
}
func (f *failingEnvVarRepo) Delete(string) error                      { return nil }
func (f *failingEnvVarRepo) DeleteByAppIDAndKey(string, string) error { return nil }
func (f *failingEnvVarRepo) DeleteByAppID(string) error               { return nil }
func (f *failingEnvVarRepo) BulkUpsert(string, []domain.CreateEnvVarInput) error {
	return nil
}

// recordingNotifier records the lifecycle events the worker emits so tests
// can assert a failed deployment is announced as failed, never as success.
type recordingNotifier struct {
	running   int
	failed    int
	succeeded int
}

func (n *recordingNotifier) EmitDeployQueued(string, string)         {}
func (n *recordingNotifier) EmitDeployRunning(string, string)        { n.running++ }
func (n *recordingNotifier) EmitDeploySuccess(string, string)        { n.succeeded++ }
func (n *recordingNotifier) EmitDeployFailed(string, string, string) { n.failed++ }
func (n *recordingNotifier) EmitLog(string, string, string)          {}
func (n *recordingNotifier) EmitHealth(string, HealthStatus)         {}
func (n *recordingNotifier) EmitStats(string, StatsData)             {}

// newWorkerWithMockDB wires a real Queue and Dispatcher over sqlmock so the
// worker's failure path can be observed through the SQL it issues.
func newWorkerWithMockDB(t *testing.T, notifier Notifier, envRepo domain.EnvVarRepository) (*Worker, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	dispatcher := NewDispatcher(NewQueue(db), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	worker := NewWorker(1, t.TempDir(), WorkerDeps{
		Notifier:   notifier,
		Dispatcher: dispatcher,
		EnvVarRepo: envRepo,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return worker, mock
}

func TestRunLocalDeployFailsClosedWhenEnvReadFails(t *testing.T) {
	notifier := &recordingNotifier{}
	worker, mock := newWorkerWithMockDB(t, notifier, &failingEnvVarRepo{})

	// w.log appends the failure line, then w.fail marks the deployment as
	// failed. Success must never be recorded for a broken env read.
	mock.ExpectExec("UPDATE deployments SET logs").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE deployments SET status = 'failed'").WillReturnResult(sqlmock.NewResult(0, 1))

	deploy := &domain.Deployment{ID: "deploy-1", CommitSHA: "HEAD"}
	app := &domain.App{ID: "app-1", Name: "web"}

	err := worker.runLocalDeploy(t.Context(), deploy, app)
	if err == nil {
		t.Fatal("expected deployment to fail when env vars cannot be loaded")
	}
	if !strings.Contains(err.Error(), "failed to load environment variables") {
		t.Errorf("expected wrapped env error, got %q", err.Error())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
	if notifier.failed != 1 {
		t.Errorf("expected exactly 1 deploy-failed event, got %d", notifier.failed)
	}
	if notifier.succeeded != 0 {
		t.Errorf("deployment must not be announced as success, got %d success events", notifier.succeeded)
	}
}

func TestLoadEnvVarsOrFailKeepsEmptySetValid(t *testing.T) {
	notifier := &recordingNotifier{}

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// The failure path logs; the success path also logs one line.
	mock.ExpectExec("UPDATE deployments SET logs").WillReturnResult(sqlmock.NewResult(0, 1))

	dispatcher := NewDispatcher(NewQueue(db), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	worker := NewWorker(1, t.TempDir(), WorkerDeps{
		Notifier:   notifier,
		Dispatcher: dispatcher,
		EnvVarRepo: &emptyEnvVarRepo{},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	deploy := &domain.Deployment{ID: "deploy-1", CommitSHA: "HEAD"}
	app := &domain.App{ID: "app-1", Name: "web"}

	if err := worker.loadEnvVarsOrFail(deploy, app); err != nil {
		t.Fatalf("an empty but successfully loaded env set must be valid, got: %v", err)
	}
	if worker.appEnvVars == nil {
		t.Fatal("expected appEnvVars to be initialized to an empty map, not nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

// emptyEnvVarRepo returns a valid empty variable set.
type emptyEnvVarRepo struct{ failingEnvVarRepo }

func (e *emptyEnvVarRepo) FindByAppID(string) ([]domain.EnvVar, error) {
	return []domain.EnvVar{}, nil
}
