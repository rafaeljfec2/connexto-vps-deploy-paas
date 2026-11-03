# FlowDeploy — Achados de Segurança (Código) | 2026-11-03

Relatório complementar: [`flowdeploy-security-audit-2026-11-03.md`](./flowdeploy-security-audit-2026-11-03.md)

Achados ordenados por **severidade**, depois por ID. Nenhuma correção aplicada nesta fase.

---

## Critical

### FD-SEC-001 — Criação de container no control plane sem exigir admin

| Campo | Valor |
| --- | --- |
| **Severidade** | Critical |
| **Confiança** | Confirmado |
| **Componente** | Backend — `ContainerHandler.CreateContainer` |
| **Arquivo / linhas** | `apps/backend/internal/handler/container_lifecycle_handler.go` (handler, ~47–95); registro de rota em `container_handler.go` ~98 |

**Fluxo vulnerável**

1. Atacante autentica-se com sessão de usuário **`user`** (não admin).
2. `POST /paas-deploy/v1/containers` com JSON (`image`, opcional `volumes[].hostPath`, `env`, `command`).
3. Handler chama `h.docker.CreateContainer` **sem** `RequireAdminForLocal` e **sem** `serverId` remoto.
4. Docker no host do control plane (socket montado no backend) cria o container.

**Pré-condições**

- Instância com registro/login habilitados e pelo menos um usuário não admin.
- Backend com acesso ao Docker socket (desenho normal do control plane).

**Impacto**

- Quebra explícita do modelo “mutações no host local = admin” (`RequireAdminForLocal` em list/start/stop/logs).
- Possível **execução arbitrária** via imagem maliciosa + **montagem de paths do host** (`hostPath` em `VolumeMappingRequest`) → escalada em direção a root no host do control plane.
- Compromete todos os agentes e segredos da plataforma.

**Evidência**

- `StartContainer` / `ListContainers` chamam `RequireAdminForLocal(c, serverID)` quando `serverId` está vazio; `CreateContainer` **não** chama.
- Rota protegida apenas por sessão + `RequireScope(ScopeContainersWrite)` — escopo **não** se aplica a sessão cookie (`RequireScope` é no-op sem PAT).

**Mitigação recomendada**

- Adicionar `RequireAdminForLocal(c, "")` no início de `CreateContainer` (ou restringir create local a admin de forma equivalente).
- Teste: usuário `user` recebe 403; admin 201.
- Considerar validação de `hostPath` (allowlist sob `DEPLOY_DATA_DIR`) mesmo para admin.

**Risco de regressão**

- Baixo se alinhado ao comportamento já esperado de outras rotas `/containers*`.

---

## High

### FD-SEC-002 — Inspeção de container local sem exigir admin

| Campo | Valor |
| --- | --- |
| **Severidade** | High |
| **Confiança** | Confirmado |
| **Componente** | Backend — `GetContainer` |
| **Arquivo / linhas** | `apps/backend/internal/handler/container_handler.go` ~232–241 |

**Fluxo**

- `GET /paas-deploy/v1/containers/:id` → `docker.GetContainerDetails` sempre no Docker **local**, sem `RequireAdminForLocal`, sem checagem de ownership.

**Impacto**

- Usuário não admin obtém metadados sensíveis: mounts (paths do host), IPs, labels, imagem — reconhecimento para FD-SEC-001 e ataques encadeados.

**Mitigação**

- Mesmo guard admin que `ListContainers` (~144–146) ou negar get local a não-admin.

---

### FD-SEC-003 — Operações remotas de container por ID sem vínculo ao app do usuário

| Campo | Valor |
| --- | --- |
| **Severidade** | High |
| **Confiança** | Provável |
| **Componente** | `StartContainer`, `StopContainer`, `RemoveContainer`, logs remotos |
| **Arquivo / linhas** | `container_lifecycle_handler.go`; `container_logs_handler.go` ~59–63 |

**Fluxo**

1. Usuário autenticado possui `serverId` (VPS provisionado para sua conta).
2. Envia `POST .../containers/{id}/stop?serverId={owned}` com **ID de container arbitrário** presente no host.
3. Backend valida apenas `FindByIDForUser(serverId)` e repassa ID ao agente.

**Pré-condições**

- Mais de um workload no mesmo daemon ou containers órfãos no VPS.

**Impacto**

- **BOLA horizontal** no escopo do servidor: stop/remove/logs de containers fora dos apps do usuário.

**Mitigação**

- Antes de mutação remota, resolver container → app (labels FlowDeploy) e `FindByIDAndUserID`; reutilizar padrão de `resolveRemoteRestartApp`.

---

### FD-SEC-004 — Console remoto (WebSocket) sem validar ownership do container

| Campo | Valor |
| --- | --- |
| **Severidade** | High |
| **Confiança** | Provável |
| **Componente** | `ContainerExecHandler.handleRemoteConsole` |
| **Arquivo / linhas** | `apps/backend/internal/handler/container_exec_handler.go` ~143–171 |

**Impacto**

- Shell interativo em **qualquer** container no VPS cujo ID seja conhecido.

**Mitigação**

- Ligar container→app→user antes de `ExecContainer`.

---

### FD-SEC-005 — Metadados globais de webhook payloads para qualquer usuário autenticado

| Campo | Valor |
| --- | --- |
| **Severidade** | High |
| **Confiança** | Confirmado |
| **Componente** | `AuditHandler.ListWebhookPayloads` |
| **Arquivo / linhas** | `apps/backend/internal/handler/audit_handler.go` ~97–130 |

**Impacto**

- Vazamento cross-tenant de metadados de webhooks (delivery IDs, event types, outcomes).

**Mitigação**

- Restringir a admin ou filtrar por usuário; alinhar a `ListLogs` (~62–63).

---

## Medium

### FD-SEC-006 — Registro aberto de contas

| Campo | Valor |
| --- | --- |
| **Severidade** | Medium |
| **Confiança** | Confirmado |
| **Componente** | `AuthHandler.RegisterEmail` |
| **Arquivo / linhas** | `auth_handler.go` ~120–188 |

**Mitigação**

- Flag de configuração para desabilitar registro ou modo bootstrap.

---

### FD-SEC-007 — Token de download do agente na query string

| Campo | Valor |
| --- | --- |
| **Severidade** | Medium |
| **Confiança** | Confirmado |
| **Componente** | `agentdownload.Handler`, `TokenStore.Validate` |
| **Arquivo / linhas** | `handler.go` ~26–34; `tokens.go` (token reutilizável até TTL) |

**Mitigação**

- Token one-time; evitar query string.

---

### FD-SEC-008 — Console local com shell arbitrário

| Campo | Valor |
| --- | --- |
| **Severidade** | Medium |
| **Confiança** | Confirmado |
| **Componente** | `handleLocalConsole` |
| **Arquivo / linhas** | `container_exec_handler.go` ~84–110 |

**Mitigação**

- Allowlist como no agent (`handlers_exec.go`).

---

### FD-SEC-009 — Estatísticas do host para qualquer usuário autenticado

| Campo | Valor |
| --- | --- |
| **Severidade** | Medium |
| **Confiança** | Confirmado |
| **Componente** | `SystemHandler.GetStats` |
| **Arquivo / linhas** | `system_handler.go` ~15–21 |

**Mitigação**

- Restringir a admin.

---

## Low

### FD-SEC-010 — Swagger UI público

| Campo | Valor |
| --- | --- |
| **Severidade** | Low |
| **Confiança** | Confirmado |
| **Arquivo / linhas** | `swagger.go`, `health.go` (redirect `/`) |

---

### FD-SEC-011 — UI não segrega rotas admin

| Campo | Valor |
| --- | --- |
| **Severidade** | Low |
| **Confiança** | Confirmado |
| **Arquivo / linhas** | `apps/frontend/src/app/routes.tsx` |

---

## Informational

### FD-SEC-012 — Escopos PAT não aplicam a sessão browser

`middleware/auth.go` `RequireScope` — no-op sem Bearer PAT.

### FD-SEC-013 — Endpoint “reveal” de env documentado mas ausente no código

`docs/SECURITY.md` vs `EnvVarHandler`.

### FD-SEC-014 — Log de OAuth state em falha

`auth_handler.go` `validateCallback` — higiene de logs.

---

## Priorização Fase 2

1. FD-SEC-001, FD-SEC-002, FD-SEC-005  
2. FD-SEC-003, FD-SEC-004  
3. FD-SEC-006–009  
4. FD-SEC-010–014  
