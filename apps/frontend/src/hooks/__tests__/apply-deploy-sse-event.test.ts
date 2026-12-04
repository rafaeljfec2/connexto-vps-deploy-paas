import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";
import type { Deployment, SSEEvent } from "@/types";
import { applyDeploySSEEvent } from "../apply-deploy-sse-event";

function baseEvent(overrides: Partial<SSEEvent> = {}): SSEEvent {
  return {
    type: "QUEUED",
    deployId: "deploy-1",
    appId: "app-1",
    commitSha: "abc1234",
    commitMessage: "Manual deploy triggered",
    createdAt: "2026-12-04T15:00:00.000Z",
    timestamp: "2026-12-04T15:00:01.000Z",
    ...overrides,
  };
}

describe("applyDeploySSEEvent", () => {
  it("inserts a QUEUED deploy at the top of the cache", () => {
    const qc = new QueryClient();
    const existing: Deployment = {
      id: "deploy-old",
      appId: "app-1",
      commitSha: "old",
      commitMessage: "previous",
      status: "failed",
      startedAt: null,
      finishedAt: null,
      errorMessage: "boom",
      logs: null,
      previousImageTag: null,
      currentImageTag: null,
      createdAt: "2026-12-01T00:00:00.000Z",
    };
    qc.setQueryData(["deployments", "app-1"], [existing]);

    applyDeploySSEEvent(qc, baseEvent({ type: "QUEUED" }));

    const list = qc.getQueryData<Deployment[]>(["deployments", "app-1"]);
    expect(list).toHaveLength(2);
    expect(list?.[0]?.id).toBe("deploy-1");
    expect(list?.[0]?.status).toBe("pending");
    expect(list?.[0]?.commitMessage).toBe("Manual deploy triggered");
    expect(list?.[1]?.id).toBe("deploy-old");
  });

  it("updates FAILED status and errorMessage without invalidating deployments", () => {
    const qc = new QueryClient();
    const invalidateSpy = vi.spyOn(qc, "invalidateQueries");
    qc.setQueryData<Deployment[]>(
      ["deployments", "app-1"],
      [
        {
          id: "deploy-1",
          appId: "app-1",
          commitSha: "abc1234",
          commitMessage: "Manual deploy triggered",
          status: "running",
          startedAt: "2026-12-04T15:00:01.000Z",
          finishedAt: null,
          errorMessage: null,
          logs: "building\n",
          previousImageTag: null,
          currentImageTag: null,
          createdAt: "2026-12-04T15:00:00.000Z",
        },
      ],
    );

    applyDeploySSEEvent(
      qc,
      baseEvent({
        type: "FAILED",
        message: "build failed",
        timestamp: "2026-12-04T15:05:00.000Z",
      }),
    );

    const list = qc.getQueryData<Deployment[]>(["deployments", "app-1"]);
    expect(list?.[0]?.status).toBe("failed");
    expect(list?.[0]?.errorMessage).toBe("build failed");
    expect(list?.[0]?.finishedAt).toBe("2026-12-04T15:05:00.000Z");
    expect(list?.[0]?.logs).toBe("building\n");

    const deploymentsInvalidates = invalidateSpy.mock.calls.filter((call) => {
      const arg = call[0] as { queryKey?: unknown[] } | undefined;
      return Array.isArray(arg?.queryKey) && arg.queryKey[0] === "deployments";
    });
    expect(deploymentsInvalidates).toHaveLength(0);
  });
});
