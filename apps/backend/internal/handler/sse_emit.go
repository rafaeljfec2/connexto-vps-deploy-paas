package handler

import "time"

// DeployLifecycleMeta is optional commit metadata attached to deploy SSE events.
type DeployLifecycleMeta struct {
	CommitSHA     string
	CommitMessage string
	CreatedAt     time.Time
}

func applyDeployLifecycleMeta(event *SSEEvent, meta DeployLifecycleMeta) {
	event.CommitSHA = meta.CommitSHA
	event.CommitMessage = meta.CommitMessage
	if !meta.CreatedAt.IsZero() {
		event.CreatedAt = meta.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
}

func (h *SSEHandler) EmitDeployQueued(deployID, appID string, meta DeployLifecycleMeta) {
	event := SSEEvent{
		Type:     "QUEUED",
		DeployID: deployID,
		AppID:    appID,
	}
	applyDeployLifecycleMeta(&event, meta)
	h.Emit(event)
}

func (h *SSEHandler) EmitDeployRunning(deployID, appID string, meta DeployLifecycleMeta) {
	event := SSEEvent{
		Type:     "RUNNING",
		DeployID: deployID,
		AppID:    appID,
	}
	applyDeployLifecycleMeta(&event, meta)
	h.Emit(event)
}

func (h *SSEHandler) EmitDeploySuccess(deployID, appID string, meta DeployLifecycleMeta) {
	event := SSEEvent{
		Type:     "SUCCESS",
		DeployID: deployID,
		AppID:    appID,
	}
	applyDeployLifecycleMeta(&event, meta)
	h.Emit(event)
}

func (h *SSEHandler) EmitDeployFailed(deployID, appID, message string, meta DeployLifecycleMeta) {
	event := SSEEvent{
		Type:     "FAILED",
		DeployID: deployID,
		AppID:    appID,
		Message:  message,
	}
	applyDeployLifecycleMeta(&event, meta)
	h.Emit(event)
}

func (h *SSEHandler) EmitLog(deployID, appID, message string) {
	h.Emit(SSEEvent{
		Type:     "LOG",
		DeployID: deployID,
		AppID:    appID,
		Message:  message,
	})
}

func (h *SSEHandler) EmitHealth(appID string, health SSEHealthStatus) {
	h.Emit(SSEEvent{
		Type:   "HEALTH",
		AppID:  appID,
		Health: &health,
	})
}

func (h *SSEHandler) EmitStats(appID string, stats SSEContainerStats) {
	h.Emit(SSEEvent{
		Type:  "STATS",
		AppID: appID,
		Stats: &stats,
	})
}

func (h *SSEHandler) EmitProvisionStep(serverID, step, status, message string) {
	h.Emit(SSEEvent{
		Type:     "PROVISION_STEP",
		ServerID: serverID,
		Step:     step,
		Status:   status,
		Message:  message,
	})
}

func (h *SSEHandler) EmitProvisionLog(serverID, message string) {
	h.Emit(SSEEvent{
		Type:     "PROVISION_LOG",
		ServerID: serverID,
		Message:  message,
	})
}

func (h *SSEHandler) EmitProvisionCompleted(serverID string) {
	h.Emit(SSEEvent{
		Type:     "PROVISION_COMPLETED",
		ServerID: serverID,
	})
}

func (h *SSEHandler) EmitProvisionFailed(serverID, message string) {
	h.Emit(SSEEvent{
		Type:     "PROVISION_FAILED",
		ServerID: serverID,
		Message:  message,
	})
}

func (h *SSEHandler) EmitAgentUpdateEnqueued(serverID string) {
	h.Emit(SSEEvent{
		Type:     "AGENT_UPDATE_STEP",
		ServerID: serverID,
		Step:     "enqueued",
		Status:   "running",
		Message:  "Update command enqueued",
	})
}

func (h *SSEHandler) NotifyUpdateDelivered(serverID string) {
	h.Emit(SSEEvent{
		Type:     "AGENT_UPDATE_STEP",
		ServerID: serverID,
		Step:     "delivered",
		Status:   "running",
		Message:  "Command delivered to agent",
	})
}

func (h *SSEHandler) NotifyUpdateCompleted(serverID, newVersion string) {
	h.Emit(SSEEvent{
		Type:     "AGENT_UPDATE_STEP",
		ServerID: serverID,
		Step:     "updated",
		Status:   "ok",
		Message:  newVersion,
	})
}

func (h *SSEHandler) EmitAgentUpdateError(serverID, message string) {
	h.Emit(SSEEvent{
		Type:     "AGENT_UPDATE_STEP",
		ServerID: serverID,
		Step:     "error",
		Status:   "error",
		Message:  message,
	})
}

func (h *SSEHandler) EmitSystemStats(stats SSESystemStats) {
	h.Emit(SSEEvent{
		Type:        "SYSTEM_STATS",
		SystemStats: &stats,
	})
}

func (h *SSEHandler) EmitServerStats(serverID string, stats SSESystemStats) {
	h.Emit(SSEEvent{
		Type:        "SERVER_STATS",
		ServerID:    serverID,
		SystemStats: &stats,
	})
}

func (h *SSEHandler) EmitInvalidate(resource string) {
	h.Emit(SSEEvent{
		Type:     "INVALIDATE",
		Resource: resource,
	})
}

func (h *SSEHandler) EmitInvalidateForServer(serverID, resource string) {
	h.Emit(SSEEvent{
		Type:     "INVALIDATE",
		ServerID: serverID,
		Resource: resource,
	})
}
