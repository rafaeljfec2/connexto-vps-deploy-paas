# FlowDeploy — Auditoria de Segurança do Código (Fase 1)

**Data:** 2026-11-03  
**Repositório:** `connexto-vps-deploy-paas` (FlowDeploy)  
**Versão da plataforma (package.json):** 0.2.5  
**Modo:** somente leitura — nenhuma alteração de código, infra ou produção  
**Relacionado:** achados detalhados em [`flowdeploy-security-findings-2026-11-03.md`](./flowdeploy-security-findings-2026-11-03.md)

---

## 1. Objetivo e escopo

Auditoria técnica do **código-fonte** do FlowDeploy para identificar vulnerabilidades exploráveis, falhas de autorização, superfícies de execução privilegiada e configurações inseguras **no produto**, com evidências rastreáveis (arquivo, fluxo, pré-condições).

### 1.1 Incluído

| Camada | Caminhos principais |
| --- | --- |
| Backend (control plane) | `apps/backend/**` — HTTP (Fiber), engine, webhooks, PKI, provisioner, handlers |
| Agent (VPS) | `apps/agent/**` — gRPC, execução Docker |
| Shared | `apps/shared/**` — executor, docker, git, paths |
| Proto / contratos | `apps/proto/**` (referência; generated em `apps/backend/gen/go`) |
| MCP | `apps/mcp/**` — transporte HTTP, proxy para API |
| Frontend | `apps/frontend/**` — rotas, auth client-side, API |
| Documentação normativa | `docs/SECURITY.md`, `.cursor/rules/flowdeploy-security.mdc` |

### 1.2 Excluído (explicitamente)

- Remediação ou hardening em VPS (Outcoders, OABPrev, control plane) — coberto por relatórios `connexto-security-baseline-*`.
- Testes invasivos contra ambientes externos.
- Instalação de ferramentas adicionais (`govulncheck`, Snyk CLI autenticado) quando indisponíveis no ambiente.
- Validação dinâmica em produção (deploy, migrations, alteração de firewall/containers).

---

## 2. Arquitetura investigada

FlowDeploy é um PaaS self-hosted: dashboard React → API Fiber → fila de deploy → Docker local ou agente remoto (gRPC **mTLS** com CA interna). Entradas públicas relevantes:

```
Internet ──HTTPS──► Traefik / API Fiber
                      ├── /auth/* (OAuth, email)
                      ├── /paas-deploy/v1/* (API + Swagger)
                      ├── /paas-deploy/v1/webhooks/github(+ /app)
                      ├── /paas-deploy/v1/agent/binary?token=…
                      └── /events/deploys (SSE, autenticado)
                      └── gRPC AgentService (mTLS, agentes)
Agent (VPS) ──► Docker socket local
```

**Ativos críticos:** socket Docker no control plane, CA/chaves de agentes, segredos GitHub, chave AES de tokens/env, sessões de usuário, fila de deploy.

Referência: `docs/SECURITY.md`, `docs/ARCHITECTURE.md`.

---

## 3. Metodologia

1. **Mapeamento de rotas** — `apps/backend/cmd/api/main.go`, handlers `Register` / `RegisterProtected`.
2. **Rastreamento de fluxos** — auth (`internal/middleware/auth.go`, `handler/auth_handler.go`), ownership (`EnsureAppOwnership`, `FindByIDForUser`, `RequireAdminForLocal`), webhooks (`internal/ghclient/webhook.go`), exec/console (`container_exec_handler.go`, agent `handlers_exec.go`).
3. **Contraste com regras de segurança** — `flowdeploy-security.mdc` vs implementação (ex.: admin-only no host local, mascaramento de env).
4. **Frontend** — `app/routes.tsx`, `protected-route.tsx` (defesa em profundidade; autorização real no backend).
5. **Dependências** — tentativa de `pnpm audit` no workspace; resultado inconclusivo neste ambiente (ver limitações).

Critérios de classificação: **Confirmado** apenas com evidência de código + fluxo de execução; **Provável** quando o caminho lógico é claro mas não houve PoC HTTP local; **Hipótese** não usada para vulnerabilidades reportadas como confirmadas.

---

## 4. Cobertura por área (A–G)

| Área | O que foi verificado | Resultado resumido |
| --- | --- | --- |
| **A. Auth/sessões** | OAuth state cookie, sessão opaca + hash, rate limit auth, cookies HttpOnly/Secure | Controles sólidos; sem JWT; registro aberto (ver achados) |
| **B. Autorização** | Ownership de apps/servidores; admin local; PAT scopes | **Lacunas críticas** em `CreateContainer` / `GetContainer` local; ops remotas por ID de container |
| **C. Execução/containers** | docker exec console, create com volumes, provisioner SSH | Allowlist de shell no **agent**; backend local aceita shell arbitrário (admin); create local sem guard admin |
| **D. APIs/comunicação** | Webhooks HMAC, CORS, rate limit global, SSE | Webhooks verificados antes do parse; CORS warn se `*`; SSE atrás de auth |
| **E. Secrets/dados** | EnvVar `ToResponse`, criptografia (repo), audit logs | Segredos mascarados na listagem; **webhook payloads audit expostos a qualquer user** |
| **F. Dependências** | Lockfile, audit | **Inconclusivo** nesta sessão |
| **G. Frontend** | Rotas protegidas, XSS | Sem `dangerouslySetInnerHTML` em app; rotas admin não segregadas no UI (backend deve negar) |

---

## 5. Síntese de achados

| Severidade | Confirmado | Provável | Total |
| --- | ---: | ---: | ---: |
| Critical | 1 | 0 | 1 |
| High | 2 | 2 | 4 |
| Medium | 4 | 0 | 4 |
| Low | 2 | 0 | 2 |
| Informational | 3 | — | 3 |

**Principal risco:** usuário autenticado com role **`user`** (não admin) pode, hoje, **criar containers no Docker do control plane** e **inspecionar containers locais**, contornando o modelo documentado em que operações no host local exigem admin (`RequireAdminForLocal` usado em list/start/stop/logs, mas **omitido** em create/get).

Detalhes, IDs, evidências e mitigação: [`flowdeploy-security-findings-2026-11-03.md`](./flowdeploy-security-findings-2026-11-03.md).

---

## 6. Controles bem implementados (evidência)

- **Webhook repo push:** HMAC-SHA256 antes de `json.Unmarshal` (`ghclient/webhook.go`); secret vazio rejeita assinatura (`signature.go`).
- **Webhook GitHub App:** assinatura validada antes do roteamento (`github_handler.go`).
- **Sessão:** token opaco 32 bytes; DB guarda hash (`crypto/token.go`); cookie HttpOnly (`cookie_helpers.go`).
- **OAuth CSRF:** state em cookie comparado no callback (`auth_handler.go` `validateCallback`).
- **mTLS agente:** `tls.RequireAndVerifyClientCert` no gRPC backend (`grpcserver/server.go`).
- **Env vars (API):** `IsSecret` → valor mascarado em respostas (`domain/env_var.go` `ToResponse`).
- **Exec remoto (agent):** regex de container ID + allowlist de shells (`handlers_exec.go`).
- **Rate limiting:** API 120/min IP; auth 10/min IP (`server/server.go`).

---

## 7. Limitações

1. **Sem PoC HTTP executado** nesta fase — achados Confirmados baseiam-se em análise estática e consistência com middleware existente em endpoints irmãos.
2. **`pnpm audit` / `govulncheck`** — comandos não produziram saída utilizável no ambiente WSL desta sessão; CVEs de dependências **não** foram inventariados.
3. **Snyk MCP** — não autenticado; scan SAST/SCA não rodado.
4. **Runtime** — flags `.env` de produção (CORS, `SecureCookie`, secrets) não inspecionadas; apenas código + defaults em `config`.
5. **Endpoint “reveal” de env** citado em `docs/SECURITY.md` — **não localizado** no backend; tratado como lacuna documentação vs código (informational).
6. **Agent compromise / insider com root no VPS** — fora do escopo v1 do threat model (`docs/SECURITY.md`).

---

## 8. Conclusão

A Fase 1 mapeou a superfície de ataque do monorepo e identificou **uma falha crítica de autorização no host local** (`POST /containers`) e **falhas correlatas** (inspect local, escopo de container em VPS, metadados globais de webhook). O restante do desenho (mTLS, webhooks, sessões, mascaramento de secrets na API de env) está alinhado ao modelo de segurança documentado.

**Próxima etapa recomendada (Fase 2 — mitigação):** corrigir achados **Critical/High** na ordem do relatório de findings, com testes de regressão em `handler` (padrão já usado em `container_logs_remote_test.go`, `RequireAdminForLocal`), depois re-auditar remotamente ops de container/console.

---

## 9. Registro

- AI Memory: sessão registrada em `default/rafaeljfec2-connexto-vps-deploy-paas` (página `sessions/flowdeploy-security-audit-phase1-2026-11-03.md`).
- Comandos locais (read-only): inspeção via `grep`/`read`; `pnpm audit` (sem resultado utilizável).
