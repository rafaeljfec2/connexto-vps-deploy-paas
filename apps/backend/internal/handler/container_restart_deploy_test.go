package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/service"
)

// restartAppRepo is an AppRepository stub whose lookups succeed only for the
// single app it carries, mirroring the real repository's scoped behavior.
type restartAppRepo struct {
	app *domain.App
}

func (r *restartAppRepo) FindAll() ([]domain.App, error)                { return nil, nil }
func (r *restartAppRepo) FindAllByUserID(string) ([]domain.App, error)  { return nil, nil }
func (r *restartAppRepo) FindByRepoURL(string) (*domain.App, error)     { return nil, domain.ErrNotFound }
func (r *restartAppRepo) FindAllByRepoURL(string) ([]domain.App, error) { return nil, nil }
func (r *restartAppRepo) FindByServerID(string) ([]domain.App, error)   { return nil, nil }
func (r *restartAppRepo) Create(domain.CreateAppInput) (*domain.App, error) {
	return nil, nil
}
func (r *restartAppRepo) Update(string, domain.UpdateAppInput) (*domain.App, error) {
	return nil, nil
}
func (r *restartAppRepo) Delete(string) error                          { return nil }
func (r *restartAppRepo) HardDelete(string) error                      { return nil }
func (r *restartAppRepo) UpdateLastDeployedAt(string, time.Time) error { return nil }

func (r *restartAppRepo) FindByID(string) (*domain.App, error) {
	if r.app == nil {
		return nil, domain.ErrNotFound
	}
	return r.app, nil
}

func (r *restartAppRepo) FindByIDAndUserID(_, userID string) (*domain.App, error) {
	if r.app == nil || r.app.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return r.app, nil
}

func (r *restartAppRepo) FindByName(name string) (*domain.App, error) {
	if r.app == nil || r.app.Name != name {
		return nil, domain.ErrNotFound
	}
	return r.app, nil
}

// restartDeploymentRepo records Create inputs and can simulate a pending
// deployment for the conflict path.
type restartDeploymentRepo struct {
	createdInput *domain.CreateDeploymentInput
	pending      *domain.Deployment
}

func (r *restartDeploymentRepo) FindByID(string) (*domain.Deployment, error) {
	return nil, domain.ErrNotFound
}
func (r *restartDeploymentRepo) FindByAppID(string, int) ([]domain.Deployment, error) {
	return nil, nil
}
func (r *restartDeploymentRepo) FindPendingByAppID(string) (*domain.Deployment, error) {
	if r.pending != nil {
		return r.pending, nil
	}
	return nil, domain.ErrNotFound
}
func (r *restartDeploymentRepo) FindLatestByAppID(string) (*domain.Deployment, error) {
	return nil, domain.ErrNotFound
}
func (r *restartDeploymentRepo) FindMostRecentByAppID(string) (*domain.Deployment, error) {
	return nil, domain.ErrNotFound
}
func (r *restartDeploymentRepo) FindMostRecentByAppIDs([]string) (map[string]*domain.Deployment, error) {
	return map[string]*domain.Deployment{}, nil
}
func (r *restartDeploymentRepo) Create(input domain.CreateDeploymentInput) (*domain.Deployment, error) {
	r.createdInput = &input
	return &domain.Deployment{
		ID:            "deploy-new",
		AppID:         input.AppID,
		CommitSHA:     input.CommitSHA,
		CommitMessage: input.CommitMessage,
		Status:        domain.DeployStatusPending,
	}, nil
}
func (r *restartDeploymentRepo) Update(string, domain.UpdateDeploymentInput) (*domain.Deployment, error) {
	return nil, nil
}
func (r *restartDeploymentRepo) AppendLogs(string, string) error { return nil }
func (r *restartDeploymentRepo) GetNextPending() (*domain.Deployment, error) {
	return nil, domain.ErrNotFound
}
func (r *restartDeploymentRepo) MarkAsRunning(string) error                 { return nil }
func (r *restartDeploymentRepo) MarkAsSuccess(string, string, string) error { return nil }
func (r *restartDeploymentRepo) MarkAsFailed(string, string) error          { return nil }
func (r *restartDeploymentRepo) DeleteByAppID(string) error                 { return nil }

func newRestartTestSetup(app *domain.App, deployRepo domain.DeploymentRepository) (*fiber.App, *restartDeploymentRepo) {
	appRepo := &restartAppRepo{app: app}
	appService := service.NewAppService(appRepo, deployRepo, nil, nil, nil, nil, discardLogger())

	admin := NewAppAdminHandler(AppAdminHandlerConfig{
		AppRepo:    appRepo,
		AppService: appService,
		Logger:     discardLogger(),
	})

	testApp := fiber.New()
	testApp.Use(func(c *fiber.Ctx) error {
		SetUserInContext(c, &domain.User{ID: "user-1"})
		return c.Next()
	})
	admin.Register(testApp)
	return testApp, deployRepo.(*restartDeploymentRepo)
}

func postRestart(t *testing.T, app *fiber.App, url string) (*httpResponseEnvelope, int) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(fiber.MethodPost, url, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	return parseEnvelope(t, resp), resp.StatusCode
}

type httpResponseEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   json.RawMessage `json:"error"`
}

func parseEnvelope(t *testing.T, resp *http.Response) *httpResponseEnvelope {
	t.Helper()
	var envelope httpResponseEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("failed to decode response envelope: %v", err)
	}
	return &envelope
}

func TestAppAdminRestartContainerReturnsAcceptedDeployment(t *testing.T) {
	app := &domain.App{ID: "app-1", Name: "web", UserID: "user-1"}
	testApp, deployRepo := newRestartTestSetup(app, &restartDeploymentRepo{})

	envelope, status := postRestart(t, testApp, APIPrefix+"/apps/app-1/container/restart")

	if status != fiber.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d", status)
	}
	if !envelope.Success {
		t.Fatalf("expected success envelope, got %+v", envelope)
	}

	var deployment domain.Deployment
	if err := json.Unmarshal(envelope.Data, &deployment); err != nil {
		t.Fatalf("failed to decode deployment data: %v", err)
	}
	if deployment.ID != "deploy-new" {
		t.Errorf("expected deployment id deploy-new, got %q", deployment.ID)
	}
	if deployment.AppID != "app-1" {
		t.Errorf("expected appId app-1, got %q", deployment.AppID)
	}
	if deployment.CommitSHA != "HEAD" {
		t.Errorf("expected commitSha HEAD, got %q", deployment.CommitSHA)
	}
	if deployment.Status != domain.DeployStatusPending {
		t.Errorf("expected pending status, got %q", deployment.Status)
	}
	if deployRepo.createdInput == nil {
		t.Fatal("expected a deployment to be created")
	}
	if deployRepo.createdInput.CommitMessage != service.ContainerRestartCommitMessage {
		t.Errorf("expected commit message marker %q, got %q",
			service.ContainerRestartCommitMessage, deployRepo.createdInput.CommitMessage)
	}
}

func TestAppAdminRestartContainerConflictsWhenPending(t *testing.T) {
	app := &domain.App{ID: "app-1", Name: "web", UserID: "user-1"}
	deployRepo := &restartDeploymentRepo{
		pending: &domain.Deployment{ID: "deploy-pending", AppID: "app-1", Status: domain.DeployStatusPending},
	}
	testApp, deployRepo := newRestartTestSetup(app, deployRepo)

	_, status := postRestart(t, testApp, APIPrefix+"/apps/app-1/container/restart")

	if status != fiber.StatusConflict {
		t.Fatalf("expected 409 Conflict for pending deployment, got %d", status)
	}
	if deployRepo.createdInput != nil {
		t.Error("expected no second deployment to be created while one is pending")
	}
}

func TestAppAdminRestartContainerHidesForeignApps(t *testing.T) {
	// App exists but belongs to another user: requireAppForUser must return
	// 404 without disclosing the resource.
	app := &domain.App{ID: "app-1", Name: "web", UserID: "user-other"}
	testApp, deployRepo := newRestartTestSetup(app, &restartDeploymentRepo{})

	_, status := postRestart(t, testApp, APIPrefix+"/apps/app-1/container/restart")

	if status != fiber.StatusNotFound {
		t.Fatalf("expected 404 for app owned by another user, got %d", status)
	}
	if deployRepo.createdInput != nil {
		t.Error("expected no deployment for an app outside the caller's scope")
	}
}

func TestContainerAppMatchesServer(t *testing.T) {
	remote := "server-remote"
	remoteApp := &domain.App{ID: "app-remote", ServerID: &remote}
	localApp := &domain.App{ID: "app-local"}

	tests := []struct {
		name     string
		app      *domain.App
		serverID string
		want     bool
	}{
		{"local app on local request", localApp, "", true},
		{"remote app on local request", remoteApp, "", false},
		{"remote app on matching server", remoteApp, remote, true},
		{"remote app on another server", remoteApp, "server-other", false},
		{"local app on remote request", localApp, "server-remote", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := containerAppMatchesServer(tc.app, tc.serverID); got != tc.want {
				t.Errorf("containerAppMatchesServer(%+v, %q) = %v, want %v",
					tc.app, tc.serverID, got, tc.want)
			}
		})
	}
}

func TestResolveOwnedAppFromLabelFailsClosed(t *testing.T) {
	remote := "server-remote"
	owned := &domain.App{ID: "app-1", Name: "web", UserID: "user-1"}
	foreign := &domain.App{ID: "app-2", Name: "web", UserID: "user-other"}
	remoteOwned := &domain.App{ID: "app-3", Name: "api", UserID: "user-1", ServerID: &remote}

	tests := []struct {
		name     string
		app      *domain.App
		label    string
		serverID string
		wantErr  error
	}{
		{"unmanaged container conflicts", nil, "", "", errRestartUnmanaged},
		{"missing app is not found", nil, "ghost", "", domain.ErrNotFound},
		{"foreign app is not found without disclosure", foreign, "web", "", domain.ErrNotFound},
		{"server mismatch conflicts", owned, "web", "server-other", errRestartAppMismatch},
		{"local app on remote host conflicts", owned, "web", "server-remote", errRestartAppMismatch},
		{"remote app on local host conflicts", remoteOwned, "api", "", errRestartAppMismatch},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewContainerHandler(ContainerHandlerConfig{
				AppRepo: &restartAppRepo{app: tc.app},
				Logger:  discardLogger(),
			})

			user := &domain.User{ID: "user-1"}
			app, err := handler.resolveOwnedAppFromLabel(user, tc.label, tc.serverID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
			if err != nil && app != nil {
				t.Error("expected nil app together with an error")
			}
		})
	}
}

func TestResolveOwnedAppFromLabelResolvesOwnedApps(t *testing.T) {
	remote := "server-remote"
	remoteApp := &domain.App{ID: "app-3", Name: "api", UserID: "user-1", ServerID: &remote}

	tests := []struct {
		name     string
		app      *domain.App
		serverID string
	}{
		{"local owned app", &domain.App{ID: "app-1", Name: "web", UserID: "user-1"}, ""},
		{"remote owned app on its server", remoteApp, remote},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewContainerHandler(ContainerHandlerConfig{
				AppRepo: &restartAppRepo{app: tc.app},
				Logger:  discardLogger(),
			})

			app, err := handler.resolveOwnedAppFromLabel(&domain.User{ID: "user-1"}, tc.app.Name, tc.serverID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if app == nil || app.ID != tc.app.ID {
				t.Errorf("expected app %s to resolve, got %+v", tc.app.ID, app)
			}
		})
	}
}

func TestRespondRestartDeployErrorMapsContract(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"missing resources map to 404", domain.ErrNotFound, fiber.StatusNotFound},
		{"unmanaged container maps to 409", errRestartUnmanaged, fiber.StatusConflict},
		{"app/server mismatch maps to 409", errRestartAppMismatch, fiber.StatusConflict},
		{"pending deployment maps to 409", domain.ErrDeployInProgress, fiber.StatusConflict},
		{"inspect failure maps to 500", errRestartInspectFailed, fiber.StatusInternalServerError},
		{"unexpected failure maps to 500", errors.New("db exploded"), fiber.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testApp := fiber.New()
			testApp.Post("/respond", func(c *fiber.Ctx) error {
				return respondRestartDeployError(c, tc.err)
			})

			resp, err := testApp.Test(httptest.NewRequest(fiber.MethodPost, "/respond", nil), -1)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.want {
				t.Errorf("expected status %d for %v, got %d", tc.want, tc.err, resp.StatusCode)
			}
		})
	}
}
