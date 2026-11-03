# Connexto Security Baseline — Outcoders Perimeter Hardening

**Data:** 2026-11-03  
**Servidor:** Outcoders `147.79.81.2` (agent `193d98b5-2e29-4d70-b8ba-d00568b9c88a`)  
**Escopo:** perímetro serviços de dados + diagnóstico; **OABPrev fora de escopo**  
**AI Memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`

---

## 1. Resumo executivo

| Etapa | Status |
| --- | --- |
| **A — Diagnóstico MCP + sondas externas** | **Parcial** (sem `ss`/UFW/`docker inspect` no host — SSH indisponível nesta estação) |
| **B–E — Remediação dados + firewall** | **Não concluída** — requer shell no VPS |
| **Arquitetura Traefik / agent / hostPort apps** | **Preservada** (nenhuma alteração intencional) |

**Incidente durante diagnóstico:** teste MCP `containers_stop` em `postgres` (revertido com `containers_start` imediato). Downtime breve; APIs HTTPS permaneceram 200 no endpoint live (health raso).

**Entregável operacional:** script `scripts/outcoders-perimeter-hardening.sh` para execução no **console Hostinger** ou SSH `paasdeploy@147.79.81.2`.

---

## 2. Etapa A — Evidências

### FlowDeploy MCP (2026-11-03)

| Item | Resultado |
| --- | --- |
| `servers_health` | **ok** (latency ~3 ms) |
| Rede `paasdeploy` | presente |
| **postgres** | `5432:5432`, redes bridge + paasdeploy, vol `pgdata-axiom` |
| **redis** | `6379:6379`, rede paasdeploy, vol `redis-data` |
| **minio** | `9000:9000`, bridge + paasdeploy |
| **traefik** | 80, 443, 8081, 50051 |
| Apps | 3002 / 3004 / 3005 publicados (**não alterados** nesta execução) |

### Sondas externas (auditor WSL → IP público)

| Porta | Resultado |
| --- | --- |
| **5432** | **OPEN** (exposição efetiva confirmada) |
| **6379** | closed/filtered (nesta sonda; MCP ainda declara publish) |
| **9000** | closed/filtered (idem) |
| **443** | OPEN — smoke APIs **200** (NexoSign, STT, Nexo Assist `/health/live`) |

**Interpretação:** publicação Docker em `0.0.0.0` (padrão sem `127.0.0.1:`) + possível UFW assimétrico; **5432 é o risco confirmado externamente**. Confirmar bind e cadeia firewall no host via `ss`/`ufw`/`iptables` (SSH).

### SSH desta estação

Todas as chaves em `~/.ssh/*` → `Permission denied` para `paasdeploy@147.79.81.2`.

### Capacidade MCP (write)

| Ferramenta | Teste | Resultado |
| --- | --- | --- |
| `containers_stop` / `containers_start` | postgres | **Funciona** — insuficiente sozinho (para publicação host, exige recriar sem `-p`) |
| `containers_get` remoto | — | **404** (limitação conhecida Fase 2A.3) |
| Recreate sem portas via `templates_deploy` | — | **Inadequado** (imagem/volume postgres pgvector; template publica portas por default) |

---

## 3. Etapas B–E — Plano aprovado (não executado no host)

Ordem incremental (script §):

1. Backup `docker inspect` + `ss` + UFW.
2. Recriar **postgres** sem `-p`, rede `paasdeploy`, volume `pgdata-axiom` intacto.
3. Teste interno `nc` de `connexto-digital-signer-api` → postgres/redis/minio.
4. **redis**, depois **minio** (mesmo padrão).
5. Validar externamente 5432/6379/9000 **fechadas**.
6. Revisar UFW (exemplo no script — **não auto-aplicado**).

**Preservado:** Traefik 80/443, agent 50051, hostPort apps (3002–3005), DNS, endpoints `postgres`/`redis`/`minio` nas env vars.

---

## 4. Testes obrigatórios (pós-execução no VPS)

| Teste | Comando / critério |
| --- | --- |
| Interno PG | `docker exec connexto-digital-signer-api nc -z postgres 5432` |
| Interno Redis/MinIO | idem `redis 6379`, `minio 9000` |
| Externo bloqueio | de fora: `nc -zv 147.79.81.2 5432 6379 9000` → falha |
| Traefik | HTTPS smokes **200** (paths Fase remediation) |
| Agente | MCP `servers_health` **ok** |

---

## 5. Pendência única para fechar

Executar no Outcoders:

```bash
bash ~/connexto-vps-deploy-paas/scripts/outcoders-perimeter-hardening.sh
```

(ou copiar script via console; path ajustável)

**Alternativa:** autorizar chave SSH desta estação para `paasdeploy@147.79.81.2` — o agente executa o mesmo roteiro e atualiza este relatório com `ss`/UFW pós-mudança.

---

## 6. O que continua exposto (até B–E)

| Superfície | Motivo |
| --- | --- |
| **5432** (confirmado) | Publish Docker + bind público |
| **6379 / 9000** | Publish declarado MCP; sonda externa inconclusiva/fechada |
| **3002–3005** | hostPort apps (fora do escopo automático desta tarefa) |
| **80/443/50051/8081** | Traefik + agent (necessário) |

---

**Fim — aguardando execução no host ou SSH para concluir B–E.**
