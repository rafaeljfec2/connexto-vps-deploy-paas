import type { QueryClient } from "@tanstack/react-query";
import type { App, DeployStatus, Deployment, SSEEvent } from "@/types";

function deployStatusFromEvent(type: string): DeployStatus | undefined {
  switch (type) {
    case "QUEUED":
      return "pending";
    case "RUNNING":
      return "running";
    case "SUCCESS":
      return "success";
    case "FAILED":
      return "failed";
    default:
      return undefined;
  }
}

function placeholderDeployment(
  event: SSEEvent,
  status: DeployStatus,
): Deployment {
  return {
    id: event.deployId ?? "",
    appId: event.appId ?? "",
    commitSha: event.commitSha ?? "",
    commitMessage: event.commitMessage ?? "",
    status,
    startedAt: status === "running" ? (event.timestamp ?? null) : null,
    finishedAt:
      status === "success" || status === "failed"
        ? (event.timestamp ?? null)
        : null,
    errorMessage: status === "failed" ? (event.message ?? null) : null,
    logs: null,
    previousImageTag: null,
    currentImageTag: null,
    createdAt: event.createdAt ?? event.timestamp,
  };
}

/**
 * Applies a deploy lifecycle SSE event to the React Query cache.
 * Upserts the deployments list for the app and never invalidates that query.
 */
export function applyDeploySSEEvent(qc: QueryClient, event: SSEEvent): void {
  if (!event.appId || !event.deployId) {
    return;
  }

  qc.invalidateQueries({ queryKey: ["apps"] });
  qc.invalidateQueries({ queryKey: ["app", event.appId] });
  qc.invalidateQueries({ queryKey: ["app-health", event.appId] });

  const status = deployStatusFromEvent(event.type);
  if (!status) {
    return;
  }

  qc.setQueryData<Deployment[]>(["deployments", event.appId], (old) => {
    const list = old ? [...old] : [];
    const index = list.findIndex((d) => d.id === event.deployId);

    if (index === -1) {
      return [placeholderDeployment(event, status), ...list];
    }

    const current = list[index];
    if (!current) {
      return [placeholderDeployment(event, status), ...list];
    }

    const next: Deployment = {
      ...current,
      status,
      ...(event.commitSha ? { commitSha: event.commitSha } : {}),
      ...(event.commitMessage ? { commitMessage: event.commitMessage } : {}),
      ...(event.createdAt ? { createdAt: event.createdAt } : {}),
      ...(status === "running"
        ? { startedAt: event.timestamp ?? current.startedAt }
        : {}),
      ...(status === "success"
        ? {
            finishedAt: event.timestamp ?? current.finishedAt,
            errorMessage: null,
          }
        : {}),
      ...(status === "failed"
        ? {
            finishedAt: event.timestamp ?? current.finishedAt,
            errorMessage: event.message ?? current.errorMessage,
          }
        : {}),
    };
    list[index] = next;
    return list;
  });

  qc.setQueryData<App[]>(["apps"], (old) => {
    if (!old) return old;
    return old.map((app) => {
      if (app.id !== event.appId) return app;
      return {
        ...app,
        lastDeployedAt:
          event.type === "SUCCESS" ? event.timestamp : app.lastDeployedAt,
      };
    });
  });
}
