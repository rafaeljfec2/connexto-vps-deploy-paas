# Connexto Security Baseline — Redis Audit (Outcoders, Fase 2B)

**Data:** 2026-11-03  
**Sessão:** `connexto-security-baseline-redis-audit-2026-11-03`  
**VPS:** **147.79.81.2** (Hostinger **1462450**, FlowDeploy agent **193d98b5-2e29-4d70-b8ba-d00568b9c88a**)  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Modo:** auditoria **read-only** — nenhuma alteração em produção.

---

## 1. Entrega executiva (§8)

| # | Item | Resultado |
| --- | --- | --- |
| 1 | **Estado Redis** | `running`, `Up 3 days` (MCP) |
| 2 | **Regra Hostinger 6379** | **Nenhuma** regra accept/reject explícita para 6379 |
| 3 | **Publicação Docker** | **6379:6379** declarada (MCP); HostIp **não verificável** |
| 4 | **Sondas externas** | **5× FILTERED_OR_TIMEOUT** (não OPEN) |
| 5 | **Apps dependentes** | NexoSign + STT Flow (interno `redis`); Nexo Assist **sem** Redis no env |
| 6 | **Autenticação** | **Indício de senha** nas apps (env secret); **requirepass no container** não verificável |
| 7 | **Riscos** | Publish host + ausência de regra firewall explícita ≠ prova; defense-in-depth pendente |
| 8 | **Não verificável** | `docker inspect`, `ss`/UFW no host, ping Redis autenticado, HostIp bind |

**Comparação PostgreSQL:** PG tinha regra Hostinger **accept TCP 5432** (removida em 2026-11-03). Redis **nunca** teve regra 6379 no firewall `production` — sondas externas já eram inconclusivas/fechadas na Fase 2A.

**Remediação:** **não executada** — aguardar autorização explícita.

---

## 2. Firewall Hostinger (read-only)

**Ferramentas:** `vps_firewall_get` (229611), `vps_virtual-machines_get` (1462450) — **2026-11-03 ~16:47 UTC**.

| Verificação | Resultado |
| --- | --- |
| VPS associado ao firewall | `firewall_group_id`: **229611** |
| `is_synced` | **true** |
| Regra TCP/UDP porta **6379** | **Ausente** |
| Regra preset Redis/PostgreSQL genérica | **Ausente** |
| Regras accept atuais | 22, 80, 443, 8081, 50051, 50052 |

**Conclusão firewall:** não há permissão explícita Hostinger para 6379 (contraste com PG antes da remoção da regra 857627).

---

## 3. Docker / Redis (FlowDeploy MCP)

**Ferramenta:** `containers_list` (server Outcoders).

| Campo | Valor |
| --- | --- |
| Nome | `redis` |
| ID curto | `b165b5b38e1a` |
| Imagem | `redis:7-alpine` |
| Estado | `running` |
| Uptime (status) | `Up 3 days` |
| FlowDeploy managed | `false` |
| Redes | `paasdeploy` |
| Publish (MCP) | private **6379** → public **6379** (TCP) |
| Volume | `redis-data` → `/data` |
| Mount host | `/var/lib/docker/volumes/redis-data/_data` |
| Labels / health MCP | vazios |
| Entrypoint, Cmd, env container | **Não verificável** (`containers_get` remoto 404) |
| HostIp (`0.0.0.0` vs `127.0.0.1`) | **Não verificável** (parser MCP descarta HostIp) |

---

## 4. Dependências das aplicações

**Ferramenta:** `env_list` por app (valores secretos **omitidos** neste relatório).

| App | Redis | Host / porta | Rede |
| --- | --- | --- | --- |
| **connexto-digital-signer-api** | Sim | `REDIS_HOST=redis`, `REDIS_PORT=6379`, `REDIS_USERNAME=default`, `REDIS_PASSWORD` *(secret)* | `paasdeploy` (container) |
| **connexto-stt-flow** | Sim | `REDIS_URL` *(secret — formato URL interno esperado)* | `paasdeploy` |
| **connexto-nexo-assist-api** | Não listado | — | Postgres via `DATABASE_URL` *(secret)* |

**Padrão:** acesso **interno Docker** por hostname **`redis`**, porta **6379** — **não** por IP público do VPS nas variáveis não secretas.

**Evidência indireta:** containers das APIs `healthy` / `running` (MCP) — filas/cache presumivelmente operacionais; **sem** teste `redis-cli` nesta auditoria.

---

## 5. Sondas externas TCP 6379

**Origem:** host `RAFAEL` (WSL auditor) → **147.79.81.2:6379**  
**Método:** `timeout 3s` + bash `/dev/tcp`  
**Intervalo:** 5 s entre tentativas  

| UTC | Tentativa | Resultado |
| --- | --- | --- |
| 2026-11-03T16:47:34Z | 1 | FILTERED_OR_TIMEOUT |
| 2026-11-03T16:47:42Z | 2 | FILTERED_OR_TIMEOUT |
| 2026-11-03T16:47:50Z | 3 | FILTERED_OR_TIMEOUT |
| 2026-11-03T16:47:58Z | 4 | FILTERED_OR_TIMEOUT |
| 2026-11-03T16:48:06Z | 5 | FILTERED_OR_TIMEOUT |

**Classificação:** **exposição pública não observada** nesta origem (nenhuma tentativa **OPEN**). Timeout/filtro **não** prova isolamento definitivo sem corroborar bind/firewall no host.

---

## 6. Análise e classificação

| Dimensão | Classificação |
| --- | --- |
| Exposição pública | **Não observada** (sondas 5×) |
| Firewall Hostinger | **Sem accept 6379** (favorável vs PG pré-remediação) |
| Publish Docker host | **Presente** (6379:6379) — risco residual se firewall/rede mudar |
| Uso interno apps | **Adequado** (`redis:6379` na rede `paasdeploy`) |
| Autenticação Redis | **Não verificável** no daemon; apps configuradas com **secret** (NexoSign/STT) |
| Comparação PG | PG: regra cloud + publish; Redis: **só publish** + default deny cloud |

---

## 7. Riscos identificados

| Risco | Nota |
| --- | --- |
| **Publish Docker 6379:6379** | Exposição potencial se firewall abrir 6379 ou bind público no host |
| **Auth Redis não auditada no container** | `requirepass` / `ACL` exige `docker inspect` ou console |
| **Acesso localhost no VPS** | Publish no host pode permitir conexão local com shell — não auditado |
| **MCP sem inspect remoto** | Lacuna estrutural FlowDeploy (Fase 2A.3) |

---

## 8. Limitações MCP / ferramentas

| Lacuna | Motivo |
| --- | --- |
| `docker inspect` completo | SSH indisponível; `containers_get` remoto **404** |
| Listeners / UFW / iptables | Sem shell; Hostinger sem exec OS |
| Teste `redis-cli` | Escrita/leitura proibida; sem exec remota genérica |
| HostIp bind | API listagem descarta HostIp |

**Ferramentas utilizadas (read-only):** Hostinger `vps_firewall_get`, `vps_virtual-machines_get`; FlowDeploy `containers_list`, `servers_apps`, `env_list` (3 apps).

---

## 9. Recomendação de remediação (somente proposta — não autorizada)

Prioridade **menor que PG estava** (sem accept 6379 + sondas fechadas). **Defense-in-depth** alinhada ao script existente:

1. Quando autorizado: `--backup-only` + `--step redis` em `scripts/outcoders-perimeter-hardening.sh` (remover publish, manter volume/rede/senha).
2. **Não** abrir regra 6379 no firewall Hostinger.
3. Opcional: validar `requirepass` no console antes de recriar container.

**Impacto:** NexoSign e STT Flow dependem de `redis:6379` — remediação deve preservar auth e volume `redis-data`.

---

## 10. Confirmação de escopo

Nenhum `docker stop/rm/run`, firewall, env, commit ou script de remediação foi executado nesta sessão.

---

## 11. Artefatos

| Artefato | Caminho |
| --- | --- |
| Relatório | `reports/connexto-security-baseline-redis-audit-2026-11-03.md` |
| Sessão ai-memory | `sessions/connexto-security-baseline-redis-audit-2026-11-03.md` |

**Próxima ação:** aguardar autorização explícita para remediação Docker Redis (ou encerrar baseline se PG+Redis públicos estiverem aceitos).

---

**Fim — Fase 2B Redis audit read-only.**
