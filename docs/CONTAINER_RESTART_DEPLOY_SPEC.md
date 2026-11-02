# TDD - Redeploy on Container Restart

> **Summary**: Change `containers_restart` from a Docker process restart into an asynchronous deployment of the FlowDeploy app that owns the selected container. The deployment uses the configured branch at `HEAD` and the latest persisted environment variables.
>
> **Related documentation**: [Architecture](./ARCHITECTURE.md), [Security](./SECURITY.md), [Remote SSH Deploy](./REMOTE_SSH_DEPLOY.md)

| Field           | Value                                      |
| --------------- | ------------------------------------------ |
| Tech Lead       | TBD                                        |
| Product Manager | TBD                                        |
| Team            | TBD                                        |
| Epic/Ticket     | TBD                                        |
| Status          | Draft                                      |
| Created         | 2026-10-31                                 |
| Last Updated    | 2026-10-31                                 |
| Project Size    | Medium                                     |
| Project Type    | Feature / production behavior change       |

## Context

FlowDeploy exposes container lifecycle actions through the backend API, frontend, and MCP server. The current `containers_restart` action calls Docker's restart operation directly. A Docker restart starts the same container instance from its existing container configuration; it does not replace the environment captured when that container was created.

FlowDeploy already has an asynchronous deployment pipeline. A manual deployment is persisted and queued, then a worker loads the app's current environment variables, synchronizes the configured repository branch, builds the app, replaces the container, checks health, and applies the existing failure/rollback behavior. Local and remote deployments use this pipeline, with remote execution delegated to the registered agent over gRPC mTLS.

The goal is for a user who requests a restart to get the current app configuration—including updated environment variables—rather than merely restarting a stale container. In this document, “restart” for a FlowDeploy-managed container therefore means “request a real deployment of its associated app.”

**Background**: `ContainerHandler.RestartContainer` currently calls `docker.RestartContainer` locally or `AgentClient.RestartContainer` remotely. The MCP tool `containers_restart` forwards to this API. The current deploy worker loads persisted environment variables and replaces the app container.

**Domain**: Application deployment and container lifecycle management.

**Stakeholders**: FlowDeploy operators and users, MCP clients, and engineering/operations maintainers.

## Problem Statement & Motivation

### Problems We're Solving

- **Restart retains stale environment values**: updating an app's stored environment variables does not change the environment in an already-created container. A process restart reuses the old container configuration.
- **The action does not perform a deployment**: `containers_restart` bypasses repository synchronization, image build, health checks, deployment history, and the normal rollback path. Users cannot use it to apply a configuration change reliably or track its result as a deployment.

### Why Now?

- **User driver**: operators expect a restart action to apply the latest saved environment values and explicitly requested a real deploy.
- **Technical driver**: a deployment queue and worker already exist and are the established path for loading environment variables and replacing app containers.

### Impact of NOT Solving

- **Users**: configuration changes appear saved but remain ineffective at runtime, with no clear indication that the container still uses old values.
- **Operations**: users may repeat restarts or trigger unrelated manual deploys to apply configuration, increasing operational friction.
- **Technical**: two different paths continue to claim restart/deploy behavior while only one path records and validates a deployment.

## Scope

### In Scope (V1)

- Resolve a requested container to its FlowDeploy-managed app using its FlowDeploy app label and the selected local/remote host.
- Apply the same deploy-backed semantics to the app-specific restart action, resolving the app from its authenticated app ID instead of a container label.
- Cover both existing HTTP restart routes: `/containers/{id}/restart` and `/apps/{id}/container/restart`.
- Treat `containers_restart` for a managed app as a request to enqueue a manual deployment using the app's configured branch at `HEAD`.
- Load the latest persisted app environment variables when the queued worker starts the deployment, using the existing local and remote deployment paths.
- Keep environment secrets out of generated Compose YAML; create or atomically replace a per-app `.env` file with mode `0600` inside a restricted directory, and clean temporary staging files without removing the canonical file needed by Compose.
- Return an asynchronous accepted response with deployment identification/status, and preserve the existing deployment status/log surfaces.
- Keep the MCP tool name and inputs stable while updating its documented behavior and returned result as needed.
- Update frontend restart feedback/invalidation to communicate that a deployment was queued rather than implying a synchronous Docker restart.
- Reject unmanaged, missing, mismatched, or ambiguously associated containers instead of falling back to the legacy Docker restart.
- Require the `deploy` authorization scope for this operation; `containers:write` alone must not authorize a deployment.
- Preserve pending-deployment conflict behavior, health checks, and the existing image rollback mechanism.
- Record the action as a container-restart-triggered deployment using the existing deployment/audit surfaces; never include environment values.

### Out of Scope (V1)

- Changing `containers_start` or `containers_stop` semantics.
- Supporting redeploy of arbitrary unmanaged Docker containers.
- Deploying a pinned last-successful commit instead of the configured branch's current `HEAD`.
- Adding a new gRPC RPC, changing protobuf messages, or changing the agent deployment protocol.
- Changing how environment variables are stored, encrypted, edited, or revealed.
- Adding a new deployment strategy, canary rollout, or zero-downtime guarantee.

### Future Considerations

- Offer an explicit “Redeploy current deployed commit” action separately from “Deploy latest branch head.”
- Add a dedicated deployment trigger/source field if operators need to distinguish UI, API, MCP, webhook, and container-action initiated deployments in history.
- Consider a separately named “Restart process” action for managed apps only if a process-only restart is still a product requirement.

## Technical Solution

### Architecture Overview

Reuse the existing deployment queue and worker rather than reconstructing a container directly from Docker inspection data. The request handler resolves the container on the selected host, verifies it is associated with a FlowDeploy app, checks authorization and deployment conflicts, and delegates deployment creation to the existing app/deployment service path. The Compose generator must not embed app env values in `docker-compose.yml`; it must create or atomically replace the per-app `.env` file with mode `0600` inside a restricted directory, then reference that file from the service using Compose `env_file`. Put the final merged environment in the env file so app-level stored values retain their current precedence over repository configuration. Preserve the canonical file for Compose while cleaning temporary staging files safely.

The service creates a deployment for the app with the existing manual-deploy `HEAD` behavior and emits the existing queued event. The worker later reads current environment values from the environment-variable repository and performs the normal local or remote deployment. Environment values must never be copied into API responses, audit payloads, or logs.

```text
Frontend / MCP client
        |
        | POST /containers/{id}/restart[?serverId=...] or /apps/{id}/container/restart
        v
Backend handler -- auth + host/container resolution + app association
        |
        | create manual deployment (configured branch at HEAD)
        v
Deployment repository / queue -- 202 Accepted + deployment reference
        |
        v
Existing worker -- load current env vars -- build and replace container
        |                                              |
        +--> local Docker / Compose                    +--> remote agent (gRPC mTLS)
        |
        +--> existing health check, result, logs, and rollback path
```

**Key components**:

- `ContainerHandler`: validate request context, resolve local/remote container metadata, and return the accepted deployment result.
- `AppAdminHandler`: authorize the app owner and queue the same deployment for the app-specific restart endpoint.
- App/deployment service and repository: reuse the existing manual deployment creation, pending-deployment conflict, and queue notification behavior.
- Audit service: record the accepted deploy using the existing deploy-start audit event and identify the source as `container_restart` without recording secret values.
- Deployment worker: remain the source of truth for loading current environment variables and executing local/remote deployments.
- Shared Compose generator and remote deploy executor: create the protected per-app env artifact and reference it using Compose `env_file`; never serialize app env values into Compose YAML.
- Frontend and MCP clients: retain the existing restart action entry points but describe and handle the asynchronous deployment contract.

### Data Flow

1. An authorized caller invokes either the container-ID restart endpoint/MCP tool or the app-specific restart endpoint.
2. For a container-ID request, the backend requires the `deploy` scope and applies the existing local-host admin guard. For a remote host, it resolves the server under the authenticated user's ownership. `containers:write` alone is insufficient.
3. For an app-ID request, the backend requires the `deploy` scope and resolves the app under the authenticated user's ownership, following the app redeploy authorization path.
4. The container-ID path reads metadata on the selected host and resolves `paasdeploy.app` (currently the app name) to exactly one valid app. Missing, unmanaged, ambiguous, or mismatched containers fail without a Docker or deploy side effect.
5. The backend creates a deployment using the existing manual deploy behavior (`HEAD` on the app's configured branch), with a fixed `Container restart deploy triggered` commit message. Existing pending-deployment rules still apply.
6. The backend records the existing deploy-start audit event with deployment/app/server context and `source=container_restart` in audit details; it must not include environment values.
7. Both endpoints return `202 Accepted` with the deployment reference and initial status. Clients follow existing deployment status/log mechanisms.
8. The worker loads environment variables from the persisted app configuration when processing the deployment, then runs the normal build/deploy path.
9. The deployment reports success or failure through existing deployment records, notifications, logs, health checks, and rollback handling.

If reading the persisted environment-variable set fails, the deployment must fail rather than report success with a potentially incomplete environment. An empty but successfully loaded set remains valid.

Concurrent requests for the same app must map both the pre-existing pending-deployment check and the repository's unique-conflict race to the same `409` response. A race must not leak through as an internal `500`.

### API & MCP Contract

Keep the existing endpoint and MCP tool inputs stable:

| Endpoint / Tool | Method | Description |
| --- | --- | --- |
| `/api/v1/containers/{id}/restart?serverId={serverId}` | POST | Resolve the managed app from the container ID and queue its deployment. |
| `/api/v1/apps/{id}/container/restart` | POST | Queue a deployment for the owned app ID. |
| `containers_restart` | MCP | Invoke the same deploy-backed container-ID action. |

**Success response**: `202 Accepted` using the standard response envelope. `data` contains the created deployment representation, including at least `id`, `appId`, `commitSha`, and `status` (`pending`). No environment values are returned.

```json
{
  "success": true,
  "data": {
    "id": "deployment-id",
    "appId": "app-id",
    "commitSha": "HEAD",
    "status": "pending"
  },
  "error": null,
  "meta": {}
}
```

**Errors**:

- `400` for malformed identifiers or request data.
- `401` for missing authentication; `403` for missing `deploy` scope or the container-ID endpoint's local-host admin guard.
- `404` when the container, server, or associated app is missing or outside the caller's authorized scope; do not disclose cross-owner resource existence.
- `409` when an existing container is unmanaged, ambiguous, or mismatched, or when a deployment for the app is already active (including a concurrent enqueue collision).
- `500` for unexpected host, agent, persistence, or queue failures.

Use the existing response envelope/error codes; do not add error-code strings without an approved API contract change. Never reveal another user's app/server by returning association details. The MCP description must require deployment authorization, say that this operation queues a deployment and may take time, and must not imply an immediate process restart.

### Database Changes

No schema or migration changes are expected. The existing deployment record is the durable operation/result reference.

## Risks

| Risk | Impact | Probability | Mitigation |
| --- | --- | --- | --- |
| A container cannot be reliably mapped to exactly one app, especially on remote hosts. | High | Medium | Require the managed-app label, resolve only on the selected host, verify app/server association, and fail closed on missing or ambiguous matches. |
| The deployment is accepted but later fails to build, start, or pass health checks. | Medium | Medium | Return the deployment ID immediately; use existing deployment status/logs, health checks, and rollback path. |
| New environment values are incompatible with the app; the current rollback restores the previous image but reuses the current environment values. | High | Medium | Surface failure through deployment status/logs; document operator recovery by restoring known-good values and triggering another deployment. Do not claim automatic environment rollback because env history is not currently part of the deployment record. |
| The configured branch advances between requests, so the action deploys code newer than the last successful deployment. | Medium | Medium | Explicitly document configured-branch `HEAD` semantics and verify users can identify the deployed commit using existing deployment details/logs. |
| Secret environment values leak while resolving or logging the deployment request. | High | Low | Reuse the existing encrypted-at-rest repository and mTLS deploy path; never log values or put them in API/MCP/audit responses. |
| A changed asynchronous response surprises existing frontend or MCP clients. | Medium | Medium | Preserve request inputs, update action descriptions and UI feedback, and add API/MCP contract tests for `202` and deployment reference data. |
| Secret env values are exposed through generated deploy artifacts. | High | Medium | Never embed them in Compose YAML; use an owner-readable env file (`0600`), restrict its directory, and clean transient artifacts without logging contents. |

## Implementation Plan

| Phase | Task | Description | Owner | Status | Estimate |
| --- | --- | --- | --- | --- | --- |
| 1 - Backend contract | Resolve managed app | Resolve local and remote container IDs and the `paasdeploy.app` app-name label to one FlowDeploy app; validate caller/server association; fail closed when unsupported. | TBD | TODO | 0.5-1 day |
| 1 - Backend contract | Authorize and queue deployment | Update both restart routes to require `deploy`, resolve the associated app, create the deployment through the existing service path, write the start audit event/trigger marker, map enqueue races to `409`, and return `202` with deployment data. | TBD | TODO | 0.5-1 day |
| 1 - Worker behavior | Fail closed on env read errors | Update local and remote worker paths so env repository read errors fail the deployment; an empty successful read remains valid. | TBD | TODO | 0.5 day |
| 1 - Secret handling | Protect generated artifacts | Keep app env values out of generated Compose YAML; create/atomically replace a per-app `.env` as mode `0600` in a restricted directory and safely clean temporary files in local and remote deploy paths. | TBD | TODO | 0.5-1 day |
| 1 - Conflict mapping | Normalize concurrent requests | Map repository uniqueness conflicts caused by concurrent enqueues to the same `409` contract as an already-pending deployment. | TBD | TODO | 0.5 day |
| 2 - Clients | MCP and frontend | Update tool description, API response types if required, mutation feedback, and relevant cache invalidation. | TBD | TODO | 0.5 day |
| 3 - Verification | Tests and rollout | Add local/remote handler, service, MCP, and frontend contract coverage; validate deployment env application and failure behavior in staging. | TBD | TODO | 0.5-1 day |

**Dependencies**:

- Existing deployment repository, queue, notifier, and worker.
- Existing local Docker metadata and remote agent container-list/deploy capabilities.
- Existing app environment-variable repository and secret encryption configuration.
- Existing deployment history/status/log APIs used by frontend and MCP consumers.

## Security Considerations

### Authentication & Authorization

- Require the `deploy` scope because the action now synchronizes code, builds an image, and replaces an app container. A PAT with only `containers:write` must be rejected.
- Keep `RequireAdminForLocal` for the container-ID operation against the control-plane host. The app-ID operation follows the existing app redeploy ownership and deploy-scope authorization path.
- Resolve remote servers under the authenticated user's ownership; do not trust a client-supplied `serverId` alone.
- Verify the associated app belongs to the caller or is otherwise authorized for the selected server before creating a deployment.
- Do not use an unscoped app lookup as the only authorization check.

### Data Protection

- Persisted environment values remain encrypted at rest in the database and are sent to remote agents only over the existing gRPC mTLS connection.
- Current local and remote deploy generation writes values into `docker-compose.yml` and creates that file with mode `0644`; the current deploy paths do not materialize a per-app `.env` file. This is not acceptable for the restart-triggered deploy: keep app env values out of Compose YAML and create a per-app `.env` file with mode `0600` in a restricted app directory, referenced by the service through Compose `env_file`. The env file is plaintext while at rest on disk; treat it as a secret-bearing runtime artifact, atomically replace it, never log it, and preserve it only as long as Compose/runtime requires. Clean temporary staging files safely after success or failure.
- Do not include environment values in logs, API/MCP responses, audit payloads, traces, or error messages.
- The request body remains empty; the caller cannot provide replacement environment values through this action.

### Audit Failure Policy

Audit persistence follows the existing best-effort `AuditService` contract: an audit write failure does not undo an already-enqueued deployment, but it must be logged with deployment/app identifiers and surfaced to operational monitoring. The deploy-start audit record must include `source=container_restart` and must not include env values.

### Privileged Container Operations

The backend's Docker socket access is host-privileged. The request must operate only on the resolved container and its validated associated app; it must not accept Docker command arguments or arbitrary labels from the caller.

## Testing Strategy

| Test Type | Scope | Required Evidence |
| --- | --- | --- |
| Unit | App/container association and deployment request orchestration | Managed association resolves to one app; unmanaged, missing, mismatch, unauthorized, and ambiguous cases fail without invoking a restart/deploy side effect. |
| Authorization | API and MCP PAT scopes | A PAT with only `containers:write` is denied; a PAT with `deploy` and valid app/server access can enqueue the deployment; local-host admin restrictions remain enforced. |
| Integration | Both backend restart routes, local and remote | Valid requests enqueue a deployment, return `202` with its ID/status, and preserve `409` for a pending deployment. |
| Contract | MCP tool and API response | Existing MCP input remains accepted; response identifies a pending deployment; documentation makes asynchronous behavior explicit. |
| Audit | Deployment start event | A `container_restart` source marker and deployment/app/server context are recorded; no environment values are present. |
| Secret handling | Local and remote generated deployment artifacts | `docker-compose.yml` contains no app env values; a per-app `.env` is created as needed with mode `0600` in a restricted directory, updated atomically, and temporary files are cleaned safely after execution/rollback. |
| Worker integration | Local and remote deployment execution | A changed persisted env value is loaded at worker execution time and reaches the replacement container; secret values are absent from logs/responses. |
| Frontend | Container and app restart mutations | Both UI actions report a queued deployment and invalidate/refresh deployment and container data without claiming synchronous restart success. |

**Critical scenarios**:

- Update an app env variable, invoke `containers_restart`, and verify that the replacement container receives the new value.
- Verify both local and remote app paths.
- Verify an unmanaged container is not restarted and does not create a deployment.
- Verify a container ID from one server cannot trigger a deployment for an app on another server or belonging to another user.
- Verify pending deployments return the existing conflict response.
- Send concurrent restart requests for the same app; at most one deploy is queued and every conflicting request returns `409`, not `500`.
- Verify an environment-variable repository read failure fails the deployment; an empty successfully loaded variable set remains valid.
- Verify the per-app `.env` file is created when absent, replaced atomically, uses mode `0600`, and temporary staging files are removed on success and failure.
- Verify build/health-check failure is visible through deployment status/logs and follows existing rollback behavior.
- Verify no environment value is included in backend logs, audit events, MCP output, or API output.
- Force audit persistence failure; the already-enqueued deploy remains accepted and an operational error is emitted without secret values.

## Monitoring & Observability

Use existing deployment records, logs, notifier events, and status surfaces; do not introduce a new observability dependency for this change.

| Signal | Target / Alert Threshold | Required Dimensions |
| --- | --- | --- |
| `container_restart` enqueue failure rate | For `stage=enqueue`, compute `outcome=error / (outcome=accepted + outcome=error)`; alert above 1% over 5 minutes. Expected conflicts are reported separately and excluded. | App ID, server ID, outcome, failure category, source marker. |
| `container_restart` deployment success rate | Compute terminal `success` deployments divided by all terminal deployments with the fixed restart commit-message marker; investigate below 99% over a rolling 24-hour window after rollout. | Deployment ID, app ID, local/remote mode, terminal status, source marker. |
| `container_restart` deployment duration | Compute p95 from `started_at` to `finished_at` for deployments with the fixed restart commit-message marker; investigate above 2x the preceding 7-day manual-deployment p95 baseline for 15 minutes. | Deployment ID, app ID, phase, local/remote mode, source marker. |
| `container_restart` audit write failures | Alert on any `container_restart_audit_write_failed` structured event in a 5-minute window. | Deployment ID, app ID, event type, source marker. |

Emit structured `slog` events for `container_restart_enqueue` with `stage=validation|enqueue` and an outcome (`attempted`, `accepted`, `rejected`, `error`, or `conflict`), plus app/server/deployment identifiers where available. Only `stage=enqueue` outcomes `accepted` and `error` form the enqueue-failure denominator; expected `conflict` is excluded. If the existing audit persistence call fails, emit `container_restart_audit_write_failed` with `source=container_restart`, deployment/app IDs, and event type. Never log environment values, Git credentials, or secret payloads. Calculate deployment success and p95 duration from deployment rows whose commit message is `Container restart deploy triggered`; record the same source marker in deploy-start audit details. Calculate the manual-deploy p95 baseline from the seven days before rollout. Configure the queries and alert rules in the existing operational log/metrics backend before production rollout; rollout is blocked if these signals cannot be queried or alerted on.

## Rollback Plan

### Rollback Triggers

- The `container_restart` enqueue failure rate exceeds 1% for 5 minutes, using `error / (accepted + error)` for enqueue-stage events.
- The terminal deployment success rate falls below 99% over a rolling 24-hour window and is attributable to this change; pause rollout and revert if the regression persists.
- The `container_restart` deployment p95 exceeds 2x the pre-rollout 7-day manual-deploy p95 for 15 minutes and is attributable to this change.
- Managed containers are incorrectly associated with an app/server, or a caller can trigger a deployment outside their authorized scope.
- The new asynchronous response causes a material MCP or frontend regression.

### Rollback Steps

1. Revert the backend behavior change so the endpoint returns to the prior direct Docker restart semantics, or disable the new behavior through a release rollback if a feature switch is introduced.
2. Re-deploy the previous backend/agent/frontend versions as applicable. No database rollback is expected because this spec adds no schema changes.
3. Verify both prior restart entry points. For a failed deployment, confirm the existing rollback restored the previous image; it reuses the latest environment values and does not restore historical env values.
4. If the new values prevent the previous image from becoming healthy, restore known-good values through the normal app env configuration and trigger a deployment. Keep failed deployment records and logs for diagnosis; do not remove or expose environment values while investigating.

Before release, verify the documented image rollback and operator recovery path in staging. Do not represent image rollback as environment rollback; environment history/versioning is outside this spec.

## Open Questions

- **Resolved for this draft**: use configured branch `HEAD`, not the last deployed commit; reject containers that cannot be associated with a FlowDeploy app; keep MCP tool inputs stable.
- **Owner/team/ticket**: TBD; fill before implementation is scheduled.
- **Rollback verification**: confirm local and remote worker rollback restore the previous image; verify operator recovery if the current environment values are incompatible with that image.
- **Operational readiness**: confirm the existing log/metrics backend can query the defined structured events and deployment source marker, then configure the specified alerts before production rollout.
- **Secret artifact verification**: confirm local and remote Compose generation no longer serializes app env values to `docker-compose.yml` and that `.env` permissions remain restrictive across replacement and rollback.

## Approval & Sign-off

| Role | Name | Status | Date |
| --- | --- | --- | --- |
| Product | TBD | Pending | TBD |
| Technical Lead | TBD | Pending | TBD |
| Operations | TBD | Pending | TBD |
