# Connexto Security Baseline — Fase 2A.3 (Auditoria FlowDeploy MCP)

**Data:** 2026-11-03  
**Modo:** READ-ONLY — nenhuma alteração de firewall, Docker, Compose, DNS, Cloudflare ou produção.  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Entradas preservadas:** Fase 1, Fase 2A, Fase 2A.1 (se aplicável), Fase 2A.2  

---

## 1. Resumo executivo

A Fase 2A.3 esgotou as capacidades **read-only** do FlowDeploy MCP contra o control plane (`191.252.203.58`) e os agentes **Outcoders** (`147.79.81.2`) e **OABPrev** (`186.248.201.234`), **sem** solicitar chaves SSH ao operador.

**Principais achados:**

- O MCP **não implementa** consulta de firewall (`ufw`/`iptables`/`nft`) nem execução remota arbitrária (`ss`, `docker inspect` completo com `HostIp`). O único canal SSH administrativo exposto ao MCP é `servers_manage` com **ações fixas** (ex.: `agent_logs`), não um shell read-only genérico.
- **`containers_get` remoto não funciona** para VPS agentes: o backend resolve inspeção apenas via Docker local do control plane; IDs/nomes retornados por `containers_list` remoto resultam em **404**. Inspeção detalhada remota continua bloqueada no produto, não apenas por permissão.
- **Outcoders:** inventário Docker, redes, volumes, stats e dependências app→dados **confirmados** via MCP; bind IP exato (`0.0.0.0` vs `127.0.0.1`) **não** é exposto na API (HostIp descartado no parser Docker do shared).
- **OABPrev:** após falhas intermitentes (`500`/`503`), `containers_list` listou stack completa de observability com **caminhos de configuração no host** (`/home/oab-api/observability/*.yml`); conteúdo dos arquivos **não** foi lido. `servers_manage`/`agent_logs` **bloqueado** por **host key SSH divergente** (consistente com Fase 2A.2). Agente gRPC reportou indisponibilidade em `servers_stats` enquanto heartbeat permanecia `online`.
- **Classes A/B da Fase 2A mantidas**; lacunas on-host (firewall, bind confirmado, `prometheus.yml`, conexões ativas) **permanecem**, com caminho preferencial: **SSH read-only autenticado** ou evolução do FlowDeploy (Inspect remoto + HostIp na API).

**Recomendação:** **não iniciar Fase 2B** até fechar lacunas de bind/firewall ou aceitar risco documentado. **SSH continua necessário** para evidência definitiva de bind e firewall; MCP complementou topologia e publicações Docker, não substituiu o host.

---

## 2. Ferramentas MCP — inventário e classificação

Catálogo: namespace `user-flowdeploy-mcp` (58 ferramentas). Avaliação **desta sessão** (2026-11-03):

| Capacidade desejada | Ferramenta MCP | Classificação | Evidência |
| --- | --- | --- | --- |
| Listar servidores | `servers_list`, `servers_get` | **Disponível e utilizável** | 2 agentes online |
| Health / stats servidor | `servers_health`, `servers_stats` | **Parcial** | Outcoders OK; OABPrev `servers_health` 400, `servers_stats` 503 intermitente |
| Apps / env (metadados) | `apps_list`, `servers_apps`, `env_list` | **Disponível** | Dependências internas confirmadas; segredos mascarados na maioria |
| Listar containers remoto | `containers_list` | **Parcial** | Outcoders estável; OABPrev falhou 1× (`500`), OK no retry |
| Inspecionar container (bind, HostConfig) | `containers_get` | **Limitação técnica** | OK no host local CP; **404** em todos os IDs/nomes remotos testados |
| Logs container remoto | `containers_logs` | **Parcial** | Prometheus OABPrev OK; Redis Outcoders timeout |
| Redes Docker | `networks_list` | **Parcial** | Outcoders OK; OABPrev falhou 1× (`500`), OK no retry |
| Volumes | `volumes_list` | **Disponível** (Outcoders) | `pgdata-axiom`, `redis-data`, etc. |
| Firewall OS | — | **Não implementada** | — |
| Exec remota read-only (`ss`, `inspect`, `ufw`) | — | **Não implementada** | — |
| Diagnóstico SSH limitado | `servers_manage` | **Parcial / bloqueio** | Outcoders `agent_logs` OK; OABPrev **host key mismatch** |
| Métricas Prometheus/Loki (conteúdo config) | — | **Não implementada** | Apenas paths via `containers_list` mounts |
| System control plane | `system_stats`, `containers_list` (local) | **Disponível** | — |

**Nota de produto (código):** `GET /containers/:id` usa `h.docker.GetContainerDetails` **somente no Docker local** (`container_handler.go`); listagem remota usa gRPC `ListContainers` no agente. Não há RPC `GetContainer`/inspect remoto no `agent.proto`.

**Nota de produto (parser):** `shared/pkg/docker/containers.go` — `parseDockerPortOutput` registra `PublicPort`/`PrivatePort` e **descarta** o prefixo `HostIp` do `docker ps`.

---

## 3. Evidências por servidor

### 3.1 Control plane (191.252.203.58)

| Item | Resultado | Confiança |
| --- | --- | --- |
| MCP alcança backend | Sim (todas as chamadas via PAT) | Confirmado |
| `containers_list` local | Backend, MCP, Traefik, apps locais | Confirmado MCP |
| `containers_get` local | `flowdeploy-backend`: publish `8080→9005`; Traefik 80/443/8081/50051 | Confirmado MCP |
| Backend `docker.sock` | Mount RW no container backend | Confirmado MCP (Fase 1) |
| Exec remota nos agentes via MCP | Apenas gRPC agente + SSH `servers_manage` limitado | Confirmado código + testes |
| Firewall / bind host OS | Não consultado | Não verificado |

### 3.2 Outcoders (147.79.81.2) — agent `193d98b5-…`

| Item | Resultado | Confiança |
| --- | --- | --- |
| Agente | `online`, v0.22.11 | Confirmado MCP |
| SO / hostname | Ubuntu 24.04.5 LTS, `srv1462450`, 4 vCPU | Confirmado `servers_stats` |
| Rede `paasdeploy` | Traefik + 3 APIs + redis + postgres + minio | Confirmado `containers_list` |
| Redes | `bridge`, `host`, `none`, `paasdeploy` | Confirmado `networks_list` |
| Publicações host | 6379, 5432, 9000 (dados); 3002–3005 (APIs); Traefik 80/443/8081/50051 | Confirmado MCP |
| Traefik config bind | `/opt/traefik/traefik.yml`, ACME `/opt/traefik/letsencrypt` | Confirmado labels/mounts |
| Apps → dados | `DB_HOST=postgres`, `REDIS_HOST=redis`, `S3_ENDPOINT=http://minio:9000` (digital-signer) | Confirmado `env_list` |
| `containers_get` / inspect remoto | 404 (redis, postgres, traefik, IDs curtos e nomes) | Confirmado execução |
| `containers_logs` redis | Timeout backend | Bloqueio técnico/latência |
| `servers_manage agent_logs` | Journal do agente via SSH (sucesso) | Confirmado execução |
| Bind IP (`0.0.0.0` vs `127.0.0.1`) | API não expõe HostIp | **Não verificado** (indício: publish Docker padrão → `0.0.0.0` quando não `127.0.0.1:` no compose) |
| Firewall OS | Sem ferramenta MCP | Não verificado |
| Sonda TCP externa (WSL auditor) | `5432` aberto em um teste; `6379`/`9000` timeout; `443` OK | **Indício externo** (path de rede do auditor ≠ prova de UFW) |

### 3.3 OABPrev (186.248.201.234) — agent `c9b5d4aa-…`

| Item | Resultado | Confiança |
| --- | --- | --- |
| Agente heartbeat | `online` | Confirmado MCP |
| `containers_list` | Falha inicial `500`; retry OK — 10 containers | Confirmado execução |
| App FlowDeploy | `oabprev-integration-suite` :3000→**3050**, Traefik `oabprev.connexto.com.br`, rede `paasdeploy` | Confirmado MCP |
| Observability | Projeto compose `/home/oab-api/observability`, rede `observability_default` | Confirmado MCP |
| Prometheus | :9090, mount `prometheus.yml` | Confirmado MCP |
| Loki | :3100, `loki-config.yaml` | Confirmado MCP |
| Grafana | :4000 (container :3000) | Confirmado MCP |
| node_exporter | :9100 | Confirmado MCP |
| cAdvisor | :8085 (container :8080) | Confirmado MCP |
| Promtail | Sem portas publicadas; socket Docker RW | Confirmado MCP |
| Portainer | :3001, rede `portainer-net`, socket RW | Confirmado MCP |
| Redes | `observability_default`, `paasdeploy`, `portainer-net`, `bridge` | Confirmado `networks_list` (retry) |
| Env app vs observability | Sem refs Prometheus/Grafana; `DATABASE_URL` secreto | Confirmado `env_list` (chaves) |
| `servers_stats` | `503 agent unreachable` (port 50052) | Confirmado execução (intermitente) |
| `servers_health` | `400 health check failed` | Confirmado execução |
| `servers_manage agent_logs` | `502 SSH host key mismatch` | Confirmado execução |
| Conteúdo `prometheus.yml` / Promtail | Paths conhecidos; leitura não disponível no MCP | Não verificado |
| Host key SSH RSA | Permanece **não confiável** até validação independente (Fase 2A.2) | Confirmado Fase 2A.2 |
| Sonda TCP externa (WSL) | Timeouts em 9090/3050; `443` refused | Indício externo inconclusivo |

---

## 4. Matriz de portas atualizada

Legenda **Confiança bind/firewall:**  
- **CE** = Confirmado por execução  
- **CC** = Confirmado por configuração (compose/MCP mounts, sem HostIp)  
- **IN** = Indício  
- **HP** = Hipótese  
- **NV** = Não verificado  

| VPS | Porta | Serviço | Bind | Publicação Docker | Firewall | Consumidores | Evidência | Confiança | Classe |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Outcoders | 6379 | Redis | NV (HP `0.0.0.0`) | `6379:6379`, rede `paasdeploy` | NV | APIs via hostname `redis` | MCP list + env | Alta dependência app; bind/firewall NV | **A** |
| Outcoders | 5432 | Postgres pgvector | NV (HP `0.0.0.0`) | `5432:5432`, vol `pgdata-axiom` | NV | APIs `DB_HOST=postgres` | MCP + env | Idem; sonda externa 5432 IN | **A** |
| Outcoders | 9000 | MinIO | NV (HP `0.0.0.0`) | `9000:9000` | NV | `S3_ENDPOINT=http://minio:9000` | MCP + env | Idem | **A** |
| Outcoders | 3002 | stt-flow API | NV | `3000→3002` + Traefik | NV | Clientes HTTPS Traefik | MCP labels | Traefik CC; bind NV | **B** |
| Outcoders | 3004 | digital-signer API | NV | `3000→3004` + Traefik | NV | NexoSign / Traefik | MCP + env | Idem | **B** |
| Outcoders | 3005 | nexo-assist API | NV | `3000→3005` + Traefik | NV | Vercel + Traefik | MCP | Idem | **B** |
| Outcoders | 80/443 | Traefik edge | NV | Publicado | NV | Internet | MCP | Edge legítimo | **C** |
| Outcoders | 8081 | Traefik dashboard? | NV | Publicado | NV | Admin | MCP | NV uso | **B** |
| Outcoders | 50051 | gRPC agent | NV | Publicado | NV | Control plane mTLS | MCP | Necessário operação | **C** |
| OABPrev | 9090 | Prometheus | NV | `9090:9090` | NV | Stack interna / operadores | MCP mounts | scrape targets NV | **A** |
| OABPrev | 3100 | Loki | NV | `3100:3100` | NV | Promtail (rede interna) | MCP | Promtail sem publish | **A** |
| OABPrev | 9100 | node_exporter | NV | `9100:9100` | NV | Prometheus scrape | MCP | Idem | **A** |
| OABPrev | 8085 | cAdvisor | NV | `8080→8085` | NV | Monitoramento | MCP | Idem | **A** |
| OABPrev | 4000 | Grafana | NV | `3000→4000` | NV | Operadores (DNS Fase 2A) | MCP | UI admin | **B** |
| OABPrev | 3001 | Portainer | NV | `9000→3001` | NV | Admin Docker | MCP | Alto risco se público | **B** |
| OABPrev | 3050 | oabprev-integration-suite | NV | `3000→3050` + Traefik | NV | Integrações / Traefik | MCP | Idem Outcoders apps | **B** |
| OABPrev | 80/443 | Traefik | NV | Publicado | NV | Internet | MCP | 443 refused sonda WSL IN | **C** |
| CP | 9005 | flowdeploy-backend | NV | `8080→9005` | NV | Admin/API direto | MCP local get | Traefik primário CC | **B** |

**Preservado da Fase 2A:** racional das classes A/B/C; ordem de remediação sugerida; fingerprint SSH OABPrev não confiável.

---

## 5. Dependências identificadas (reforço)

- **Outcoders:** consumo de dados **only** via rede Docker (`postgres`, `redis`, `minio`) — reforçado `env_list` 2026-11-03.
- **OABPrev:** observability **isolada** em `observability_default`; app de integração em `paasdeploy` only; Promtail coleta logs via Docker socket **sem** exposição de porta.
- **Cross-VPS:** nenhuma env FlowDeploy ligando OABPrev app às portas 9090/4000/etc.

---

## 6. Lacunas ainda existentes

| Lacuna | Por que o MCP não fechou |
| --- | --- |
| Bind address exato por porta | `containers_get` remoto inexistente; HostIp omitido no list |
| UFW / iptables / nft | Sem ferramenta; sem SSH read-only |
| `ss -lntup` / conexões ativas | Sem exec remota genérica |
| Conteúdo `prometheus.yml`, Promtail, compose observability | Sem leitura de arquivos no host |
| Clientes TCP externos desconhecidos | Sem netstat/conntrack |
| OABPrev agent gRPC instável | `503`/`400` vs heartbeat |
| Validação host key OABPrev | `servers_manage` recusa SSH |

---

## 7. Comandos / ferramentas executados (sanitizados)

**FlowDeploy MCP:** `servers_list`, `servers_get`, `servers_health`, `servers_stats`, `servers_apps`, `servers_manage` (action `agent_logs`), `apps_list`, `containers_list`, `containers_get`, `containers_logs`, `networks_list`, `volumes_list`, `env_list`, `system_stats`.

**Código consultado (read-only):** `container_handler.go`, `handlers_containers.go` (agent), `shared/pkg/docker/containers.go`, `container_exec_handler.go` (console WS — fora do MCP).

**Sonda TCP opcional (WSL auditor):** `/dev/tcp` e `nc` para amostra de portas — resultados **não** tratados como firewall definitivo.

**Não executado (proibido ou indisponível):** `ufw`, `iptables`, `nft`, `ss`, `docker inspect` remoto via MCP, alteração de `known_hosts`.

---

## 8. Higiene de segredos (observação)

`env_list` expôs valores que deveriam estar marcados como secretos (ex.: credenciais legadas não mascaradas em apps antigos). **Valores não reproduzidos neste relatório.** Recomenda-se marcar `isSecret` no painel e rotacionar credenciais afetadas.

---

## 9. Recomendação — próxima etapa

1. **Fase 2A.4 (proposta):** SSH read-only autenticado — Outcoders (`paasdeploy@147.79.81.2`) e OABPrev **somente após** validação out-of-band da host key RSA (`fjyZZHqWFccS4R2MXCPjWpv3oMGov0PwX8mAFBf8i3k` vs registro de confiança).
2. **Paralelo produto (opcional):** implementar inspect remoto no agente + expor `HostIp` no MCP; documentar limitação atual.
3. **Corrigir instabilidade OABPrev:** investigar gRPC `:50052` (`servers_stats`/`containers_list` flapping) antes de depender só do MCP.
4. **Fase 2B:** permanece **bloqueada** até bind + firewall confirmados ou aceite formal de risco.

---

## 10. Necessidade real de SSH

| Objetivo | MCP suficiente? | SSH necessário? |
| --- | --- | --- |
| Topologia Docker / portas publicadas | **Sim** (com ressalvas OABPrev) | Não |
| Dependências app (env hostnames) | **Sim** | Não |
| Bind `0.0.0.0` vs `127.0.0.1` | **Não** | **Sim** (`docker inspect`, `ss -lntup`) |
| Firewall OS | **Não** | **Sim** |
| Conteúdo Prometheus/Loki/Promtail | **Não** (só paths) | **Sim** (ou backup/automação futura) |
| Diagnóstico agente OABPrev via journal | Parcial (`agent_logs` **bloqueado** por host key) | **Sim** (ou corrigir `known_hosts` no CP após validação) |

**Conclusão:** MCP **reduz** incerteza arquitetural da Fase 2A, mas **não elimina** SSH para baseline de hardening de portas.

---

## 11. Critério de conclusão Fase 2A.3

| Critério | Atendido? |
| --- | --- |
| Ferramentas MCP relevantes avaliadas | **Sim** |
| Consultas read-only possíveis executadas | **Sim** |
| Lacunas restantes identificadas | **Sim** |
| Matriz atualizada | **Sim** |
| Relatório + ai-memory | **Sim** (esta página + wiki) |

**Aguardar autorização explícita do responsável antes da Fase 2B ou restrição de portas.**

---

---

## Apêndice A — Ledger ferramentas MCP read-only

Escopo: ferramentas que exigem apenas scope `read` (ou consulta). Mutáveis/destructive **N/A** por política da fase.

| Ferramenta | Status | Nota |
| --- | --- | --- |
| `servers_list` | **Usada** | |
| `servers_get` | **Usada** | |
| `servers_health` | **Usada** | OABPrev falhou |
| `servers_stats` | **Usada** | OABPrev 503 intermitente |
| `servers_apps` | **Usada** | |
| `apps_list` | **Usada** | |
| `apps_get` | **N/A** | Metadados cobertos por `servers_apps` + list |
| `apps_health` | **N/A** | Health via `containers_list` status |
| `apps_commits` | **N/A** | Fora do escopo baseline portas |
| `apps_deployments` | **N/A** | Idem |
| `containers_list` | **Usada** | |
| `containers_get` | **Usada** | Local CP OK; remoto 404 |
| `containers_logs` | **Usada** | Amostra Prometheus; Redis timeout |
| `networks_list` | **Usada** | |
| `volumes_list` | **Usada** | Outcoders |
| `env_list` | **Usada** | Chaves/hostnames only no relatório |
| `domains_list` | **N/A** | DNS coberto Fase 1 Cloudflare |
| `system_stats` | **Usada** | Control plane |
| `audit_logs` | **N/A** | Auditoria operacional usuário, não topologia |
| `audit_webhook_payloads` | **N/A** | Idem |
| `database_tls_status` | **N/A** | Sem DB template FlowDeploy nos alvos |
| `github_*` | **N/A** | Fora escopo VPS runtime |
| `images_list` / `images_dangling` | **N/A** | Não altera matriz de portas |
| `templates_list` / `templates_get` | **N/A** | Stack dados Outcoders manual |
| `servers_manage` | **Probe** | Escrita scope; teste read-like `agent_logs` only |

**Sondas TCP WSL:** opcionais, **fora** do MCP; rotuladas indício externo inconclusivo (§3.2–3.3).

---

**Fim — Fase 2A.3 READ-ONLY.**
