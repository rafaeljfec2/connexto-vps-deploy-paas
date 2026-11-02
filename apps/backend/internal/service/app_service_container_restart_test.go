package service

import (
	"io"
	"log/slog"
	"testing"

	"github.com/paasdeploy/backend/internal/domain"
)

// recordingDeploymentRepo records the Create input so tests can assert on
// the exact deployment persisted for a container-restart request.
type recordingDeploymentRepo struct {
	stubDeploymentRepo
	createdInput *domain.CreateDeploymentInput
	pending      *domain.Deployment
}

func (r *recordingDeploymentRepo) FindPendingByAppID(string) (*domain.Deployment, error) {
	if r.pending != nil {
		return r.pending, nil
	}
	return nil, domain.ErrNotFound
}

func (r *recordingDeploymentRepo) Create(input domain.CreateDeploymentInput) (*domain.Deployment, error) {
	r.createdInput = &input
	return &domain.Deployment{
		ID:            "deploy-new",
		AppID:         input.AppID,
		CommitSHA:     input.CommitSHA,
		CommitMessage: input.CommitMessage,
		Status:        domain.DeployStatusPending,
	}, nil
}

// missingAppRepo fails every lookup like the real repository does for an
// unknown app ID.
type missingAppRepo struct {
	stubAppRepo
}

func (r *missingAppRepo) FindByID(string) (*domain.App, error) {
	return nil, domain.ErrNotFound
}

func newContainerRestartTestService(appRepo domain.AppRepository, deployRepo domain.DeploymentRepository) *AppService {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAppService(appRepo, deployRepo, nil, nil, nil, nil, logger)
}

func TestTriggerContainerRestartDeployQueuesHeadDeployWithMarker(t *testing.T) {
	deployRepo := &recordingDeploymentRepo{}
	svc := newContainerRestartTestService(&stubAppRepo{app: &domain.App{ID: "app-1"}}, deployRepo)

	deployment, err := svc.TriggerContainerRestartDeploy("app-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if deployment.CommitSHA != "HEAD" {
		t.Errorf("expected commit SHA HEAD, got %q", deployment.CommitSHA)
	}
	if deployment.Status != domain.DeployStatusPending {
		t.Errorf("expected pending status, got %q", deployment.Status)
	}
	if deployRepo.createdInput == nil {
		t.Fatal("expected a deployment to be created")
	}
	if deployRepo.createdInput.CommitMessage != ContainerRestartCommitMessage {
		t.Errorf("expected commit message marker %q, got %q",
			ContainerRestartCommitMessage, deployRepo.createdInput.CommitMessage)
	}
}

func TestTriggerContainerRestartDeployConflictsWhenPending(t *testing.T) {
	deployRepo := &recordingDeploymentRepo{
		pending: &domain.Deployment{ID: "deploy-pending", AppID: "app-1", Status: domain.DeployStatusPending},
	}
	svc := newContainerRestartTestService(&stubAppRepo{app: &domain.App{ID: "app-1"}}, deployRepo)

	_, err := svc.TriggerContainerRestartDeploy("app-1")
	if err == nil {
		t.Fatal("expected ErrDeployInProgress, got nil")
	}
	if err.Error() != domain.ErrDeployInProgress.Error() {
		t.Errorf("expected ErrDeployInProgress, got %v", err)
	}
	if deployRepo.createdInput != nil {
		t.Error("expected no deployment to be created while one is pending")
	}
}

func TestTriggerContainerRestartDeployFailsClosedWhenAppMissing(t *testing.T) {
	deployRepo := &recordingDeploymentRepo{}
	svc := newContainerRestartTestService(&missingAppRepo{}, deployRepo)

	_, err := svc.TriggerContainerRestartDeploy("app-missing")
	if err == nil {
		t.Fatal("expected error for missing app, got nil")
	}
	if deployRepo.createdInput != nil {
		t.Error("expected no deployment to be created for a missing app")
	}
}
