package main

import (
	"github.com/paasdeploy/backend/internal/di"
	"github.com/paasdeploy/backend/internal/engine"
	"github.com/paasdeploy/backend/internal/handler"
)

func handleEngineEvents(app *di.Application) {
	for event := range app.Engine.Events() {
		processEvent(app, event)
	}
}

func processEvent(app *di.Application, event engine.DeployEvent) {
	meta := deployLifecycleMeta(app, event.DeployID)

	switch event.Type {
	case engine.EventTypeQueued:
		app.SSEHandler.EmitDeployQueued(event.DeployID, event.AppID, meta)
	case engine.EventTypeRunning:
		app.SSEHandler.EmitDeployRunning(event.DeployID, event.AppID, meta)
		app.NotificationService.NotifyDeployRunning(event.DeployID, event.AppID)
	case engine.EventTypeSuccess:
		app.SSEHandler.EmitDeploySuccess(event.DeployID, event.AppID, meta)
		app.NotificationService.NotifyDeploySuccess(event.DeployID, event.AppID)
		app.SSEHandler.EmitInvalidate("containers")
		app.SSEHandler.EmitInvalidate("images")
	case engine.EventTypeFailed:
		app.SSEHandler.EmitDeployFailed(event.DeployID, event.AppID, event.Message, meta)
		app.NotificationService.NotifyDeployFailed(event.DeployID, event.AppID, event.Message)
		app.SSEHandler.EmitInvalidate("containers")
		app.SSEHandler.EmitInvalidate("images")
	case engine.EventTypeLog:
		app.SSEHandler.EmitLog(event.DeployID, event.AppID, event.Message)
	case engine.EventTypeHealth:
		emitHealthEvent(app, event)
		emitNotificationHealth(app, event)
	case engine.EventTypeStats:
		emitStatsEvent(app, event)
	}
}

func deployLifecycleMeta(app *di.Application, deployID string) handler.DeployLifecycleMeta {
	if app == nil || app.DeploymentRepo == nil || deployID == "" {
		return handler.DeployLifecycleMeta{}
	}
	deployment, err := app.DeploymentRepo.FindByID(deployID)
	if err != nil || deployment == nil {
		return handler.DeployLifecycleMeta{}
	}
	return handler.DeployLifecycleMeta{
		CommitSHA:     deployment.CommitSHA,
		CommitMessage: deployment.CommitMessage,
		CreatedAt:     deployment.CreatedAt,
	}
}

func emitHealthEvent(app *di.Application, event engine.DeployEvent) {
	if event.Health == nil {
		return
	}
	app.SSEHandler.EmitHealth(event.AppID, handler.SSEHealthStatus{
		Status:    event.Health.Status,
		Health:    event.Health.Health,
		StartedAt: event.Health.StartedAt,
		Uptime:    event.Health.Uptime,
	})
}

func emitNotificationHealth(app *di.Application, event engine.DeployEvent) {
	if event.Health == nil {
		return
	}
	app.NotificationService.NotifyHealthChange(event.AppID, event.Health.Status, event.Health.Health)
}

func emitStatsEvent(app *di.Application, event engine.DeployEvent) {
	if event.Stats == nil {
		return
	}
	app.SSEHandler.EmitStats(event.AppID, handler.SSEContainerStats{
		CPUPercent:    event.Stats.CPUPercent,
		MemoryUsage:   event.Stats.MemoryUsage,
		MemoryLimit:   event.Stats.MemoryLimit,
		MemoryPercent: event.Stats.MemoryPercent,
		NetworkRx:     event.Stats.NetworkRx,
		NetworkTx:     event.Stats.NetworkTx,
		PIDs:          event.Stats.PIDs,
	})
}
