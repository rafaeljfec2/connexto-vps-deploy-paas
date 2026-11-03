# Connexto Security Baseline — Remediação (pós-limpeza OABPrev + Outcoders)

**Data:** 2026-11-03  
**Autorização:** reconfiguração de infraestrutura autorizada pelo responsável (sem usuários em produção).  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`

---

## 1. Resumo executivo

| Etapa | Status | Observação |
| --- | --- | --- |
| **A — Validar OABPrev pós-limpeza** | **Concluída** (evidência MCP + sondas) | 2 containers; observability removida; HTTPS OK |
| **B — Proteger Postgres/Redis/MinIO (Outcoders)** | **Bloqueada** | Sem SSH/shell no host a partir deste ambiente |
| **C — Portas apps 3002–3005** | **Pendente** | Requer deploy FlowDeploy após `hostPort` removido no Git + push |
| **D — Firewall** | **Pendente** | Depende de B/C e acesso ao host |

**Bloqueio principal:** desta estação (WSL), `paasdeploy@147.79.81.2` e `191.252.203.58` retornam `Permission denied (publickey)`. O FlowDeploy MCP opera no control plane e alcança o agente Outcoders via gRPC, mas **não** expõe execução remota genérica (`docker inspect`, recriação de containers de dados, `ufw`).

---

## 2. Estado inicial (baseline desta sessão)

### OABPrev (`186.248.201.234`)

**FlowDeploy MCP `containers_list` (2026-11-03):**

| Container | Publicação host | Rede |
| --- | --- | --- |
| `oabprev-integration-suite` | `3050→3000` | `paasdeploy` |
| `traefik` | 80, 443, 8081, 50051 | `paasdeploy` |

**Removidos (confirmado):** Prometheus, Loki, Grafana, node_exporter, cAdvisor, Portainer, Promtail — **não** aparecem no inventário MCP.

**Redes Docker ainda presentes (resíduo, sem containers associados na listagem):** `observability_default`, `portainer-net` — **não** implica portas abertas; limpeza opcional com `docker network rm` quando houver shell no host.

**Health:** `apps_health` → `healthy` / `running`.

**Sondas externas (WSL auditor):**

| Porta | Serviço removido | Resultado |
| --- | --- | --- |
| 9090, 3100, 9100, 8085, 4000, 3001 | Observability / Portainer | **closed/filtered** |
| 3050 | App (publicação Docker ainda declarada) | **closed/filtered** (provável UFW ou bind; MCP ainda mostra mapping) |
| 443 | Traefik | **OPEN** |
| 80 | HTTP | closed/filtered |

**HTTPS:** `https://oabprev.connexto.com.br/health` → **200**.

**Host key SSH OABPrev:** não utilizada nesta sessão (política mantida).

### Outcoders (`147.79.81.2`)

**Publicações host (MCP):**

| Serviço | Porta host | FlowDeploy managed |
| --- | --- | --- |
| postgres | 5432 | não |
| redis | 6379 | não |
| minio | 9000 | não |
| stt-flow | 3002 | sim |
| digital-signer | 3004 | sim |
| nexo-assist | 3005 | sim |
| traefik | 80, 443, 8081, 50051 | não |

**Smoke HTTPS (Traefik):**

| API | URL testada | HTTP |
| --- | --- | --- |
| NexoSign | `…/digital-signer/v1/health/live` | **200** |
| STT Flow | `…/health` | **200** |
| Nexo Assist | `…/health/live` | **200** |
| OABPrev | `…/health` | **200** |

---

## 3. Etapa A — Conclusões (OABPrev validado)

1. **Containers necessários only:** alinhado ao screenshot (suite + Traefik).
2. **Serviços de observability removidos** do inventário Docker; portas 9090/3100/9100/8085/4000/3001 **não** respondem TCP a partir do auditor externo.
3. **Aplicação acessível via HTTPS** e Traefik (200 em `/health`).
4. **3050 ainda declarada** no MCP (`publicPort: 3050`); externamente filtrada, porém **recomendada remoção** da publicação Docker (ver §6).
5. **Não** se presume fechamento só pela remoção de containers — **sondas** confirmam indisponibilidade externa das portas da tabela observability.

---

## 4. Etapa B — Bloqueio e plano (dados Outcoders)

### Por que não foi aplicado nesta sessão

- Containers `postgres`, `redis`, `minio` **não** são gerenciados pelo FlowDeploy; foram criados manualmente (sem labels compose no Redis).
- Remover publicação host exige **recriar** o container **sem** `-p` / `ports:` no host, **preservando volumes**:
  - `pgdata-axiom` (Postgres)
  - `redis-data` (Redis)
  - volume MinIO existente
- `containers_get` remoto continua **404** (limitação backend); `templates_deploy` criaria **novos** volumes/anonymous paths — **inadequado** para substituir instâncias existentes sem inspect.

### Rollback registrado (configuração anterior — MCP)

| Nome | Imagem | Redes | Host ports |
| --- | --- | --- | --- |
| postgres | `pgvector/pgvector:pg17` | bridge, paasdeploy | 5432:5432 |
| redis | `redis:7-alpine` | paasdeploy | 6379:6379 |
| minio | `minio/minio:latest` | bridge, paasdeploy | 9000:9000 |

### Procedimento operador (shell no Outcoders como `paasdeploy`)

Executar **um serviço por vez**, validar apps após cada passo.

**Pré-requisito:** capturar configuração atual:

```bash
docker inspect postgres redis minio --format '{{.Name}} {{json .Config.Env}} {{json .HostConfig.PortBindings}}'
```

**Postgres (exemplo — ajustar `-e` conforme inspect):**

```bash
docker stop postgres
docker rm postgres
docker run -d --name postgres --restart unless-stopped --network paasdeploy \
  -v pgdata-axiom:/var/lib/postgresql/data \
  pgvector/pgvector:pg17
# Repetir variáveis POSTGRES_* do inspect original
```

**Redis:**

```bash
docker stop redis
docker rm redis
docker run -d --name redis --restart unless-stopped --network paasdeploy \
  -v redis-data:/data \
  redis:7-alpine
# Se inspect mostrar requirepass, incluir --requirepass via env ou comando
```

**MinIO:**

```bash
docker stop minio
docker rm minio
docker run -d --name minio --restart unless-stopped --network paasdeploy \
  -v <volume_do_inspect>:/data \
  minio/minio:latest server /data --console-address ":9001"
```

**Validação interna (no host):**

```bash
docker exec connexto-digital-signer-api wget -qO- http://postgres:5432 2>&1 | head -1
docker exec connexto-digital-signer-api sh -c 'command -v nc && nc -z redis 6379 && nc -z minio 9000'
```

**Validação externa:** `nc -zv 147.79.81.2 5432 6379 9000` deve falhar após remediação.

---

## 5. Etapa C — Portas apps (3002–3005) e OABPrev 3050

FlowDeploy gera compose com **`expose` only** quando `hostPort` é 0/ausente (`apps/shared/pkg/compose/generator.go`).

| App | Repo local `paasdeploy.json` | hostPort atual |
| --- | --- | --- |
| STT Flow | `connexto-stt-flow/apps/api/paasdeploy.json` | 3002 |
| NexoSign | `connexto-digital-signer/apps/api/paasdeploy.json` | 3004 |
| Nexo Assist | `connexto-nexo-assist/apps/api/paasdeploy.json` | 3005 |
| OABPrev | `oabprev-integration-suite/paasdeploy.json` | 3050 |

**Ação:** remover a chave `hostPort` (ou definir `0`), **commit + push** no GitHub, **`deploy_trigger`** via MCP por app.

**Não executado nesta sessão:** alterações Git/push/deploy (requer credenciais git e escopo deploy MCP explícito).

---

## 6. Etapa D — Firewall

**Estado:** não configurado nesta sessão.

**Pré-requisito:** listar listeners no host (`ss -lntup`) **após** B e C.

**Portas públicas esperadas pós-remediação:**

| VPS | Portas |
| --- | --- |
| Outcoders | 22, 80, 443, 50051 (agent gRPC), 8081 (Traefik dashboard — revisar necessidade) |
| OABPrev | 2129 SSH, 443, 50051, 8081 |

**Lacuna:** execução UFW/nftables requer shell no host ou automação não disponível no MCP.

---

## 7. Ferramentas MCP utilizadas nesta sessão

`containers_list`, `networks_list`, `apps_health`, `apps_get` (schema `id`).

---

## 8. Testes — resumo

| Teste | Resultado |
| --- | --- |
| OABPrev containers = 2 | **PASS** |
| Portas observability externas | **PASS** (fechadas/filtradas) |
| OABPrev HTTPS /health | **PASS** (200) |
| Outcoders APIs via Traefik | **PASS** (NexoSign, STT, Nexo Assist live) |
| Remoção publicação 5432/6379/9000 | **NÃO EXECUTADO** |
| Remoção hostPort apps | **NÃO EXECUTADO** |
| Firewall | **NÃO EXECUTADO** |

---

## 9. O que continua exposto e por quê

| VPS | Exposição | Motivo |
| --- | --- | --- |
| Outcoders | 5432, 6379, 9000 | Remediação B pendente (SSH) |
| Outcoders | 3002–3005 | hostPort nos deploys Git |
| Outcoders | 80/443/50051/8081 | Traefik + agent (necessário operação) |
| OABPrev | 3050 (declarada Docker) | hostPort 3050 no `paasdeploy.json` + deploy |
| OABPrev | 443, 50051, 8081 | Traefik + agent |

---

## 10. Pendências reais

1. **SSH ou console Hostinger** no Outcoders para Etapa B (dados) e firewall.
2. **Commit/push + redeploy** FlowDeploy para remover hostPort apps (C) e OABPrev 3050.
3. **Validação independente** host key OABPrev antes de qualquer SSH administrativo no CP para OABPrev.
4. **Opcional:** remover redes Docker órfãs OABPrev (`observability_default`, `portainer-net`).

---

## 11. Próximo passo recomendado (escolha do responsável)

1. Conceder acesso SSH a `paasdeploy@147.79.81.2` a esta estação **ou** executar §4 no console do provedor.  
2. Autorizar commit/push nos quatro repositórios de app + `deploy_trigger` MCP.  
3. Reexecutar smoke tests e atualizar este relatório com estado final.

---

**Fim — remediação parcial documentada; nenhuma alteração destrutiva executada no Outcoders por falta de shell.**
