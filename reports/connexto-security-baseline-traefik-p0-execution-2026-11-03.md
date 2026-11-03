# Connexto Security Baseline — Execução P0-A Traefik (8081)

**Data:** 2026-11-03  
**Fase:** **2F** — remediação autorizada (somente firewall Hostinger)  
**VPS:** **147.79.81.2** (VM **1462450**)  
**Firewall:** `production` — ID **229611**  
**Agente:** **193d98b5-2e29-4d70-b8ba-d00568b9c88a**  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Plano:** `reports/connexto-security-baseline-traefik-p0-remediation-plan-2026-11-03.md`

---

## 1. Resumo executivo

| Critério | Resultado |
| --- | --- |
| Regra **792228** removida | **Sim** |
| Firewall sincronizado (`is_synced: true`) | **Sim** |
| **8081** acessível externamente (sonda WSL) | **Não** — 5× **TIMEOUT** TCP; HTTP admin **TIMEOUT** |
| **80 / 443 / 50051** operacionais | **Sim** — 5× **OPEN** |
| APIs Connexto HTTPS | **200** (antes e depois) |
| FlowDeploy Agent | **`servers_health`: ok** (antes e depois) |
| Traefik / Docker alterados | **Não** |
| **Conclusão** | **Remediação P0-A bem-sucedida** |

---

## 2. Estado anterior

**Consulta:** `vps_firewall_get` (229611) — **2026-11-03T17:05 UTC** (pré-delete).

| Rule ID | Protocol | Port | Action | Source |
| --- | --- | --- | --- | --- |
| 792201 | TCP | 80 | accept | any / any |
| 792202 | TCP | 443 | accept | any / any |
| 792203 | TCP | 50052 | accept | any / any |
| 792204 | TCP | 22 | accept | any / any |
| 792227 | TCP | 50051 | accept | any / any |
| **792228** | **TCP** | **8081** | **accept** | **any / any** |

`is_synced`: **true** · `updated_at`: 2026-11-03T16:37:35Z

**Regra alvo confirmada:** **792228** — TCP **8081**, ACCEPT, origem **ANY** — conforme plano 2E.

**Agente (baseline):** `servers_health` → `status: ok`, `latencyMs: 4`.

---

## 3. Alteração executada

| Ordem | Operação Hostinger MCP | Parâmetros | Resposta |
| --- | --- | --- | --- |
| 1 | `vps_firewall_delete-rule` | `firewallId`: **229611**, `ruleId`: **792228** | `{"message":"Request accepted"}` |
| 2 | `vps_firewall_sync-to-all-assigned-v-ms` | `firewallId`: **229611** | `{"message":"Request accepted"}` |

**Horário API (indicativo):** `updated_at` pós-change **2026-11-03T17:06:38Z**.

**Nenhuma** outra regra criada, alterada ou removida.

---

## 4. Sincronização

| Verificação | Resultado |
| --- | --- |
| `vps_firewall_get` após sync | `is_synced`: **true** |
| Regra **792228** | **Ausente** |
| Regras **80, 443, 50051** | **Presentes** (792201, 792202, 792227) |

---

## 5. Estado posterior

**Regras accept (5):**

| Rule ID | Port |
| --- | --- |
| 792201 | 80 |
| 792202 | 443 |
| 792203 | 50052 |
| 792204 | 22 |
| 792227 | 50051 |

**Porta 8081:** **sem** regra accept.

---

## 6. Validação de portas

**Origem:** WSL auditor · **Timeout:** 3 s · **5 tentativas** por porta (intervalo 5 s).

### Antes (`baseline-before`)

| Porta | Resultado TCP | Admin HTTP |
| --- | --- | --- |
| 80 | 5× **OPEN** | — |
| 443 | 5× **OPEN** | — |
| **8081** | 5× **OPEN** | `/dashboard/` **HTTP_200**, `/api/overview` **HTTP_200** |
| 50051 | 5× **OPEN** | — |

### Depois (`validation-after`)

| Porta | Resultado TCP | Admin HTTP |
| --- | --- | --- |
| 80 | 5× **OPEN** | — |
| 443 | 5× **OPEN** | — |
| **8081** | 5× **TIMEOUT** | `/dashboard/` **TIMEOUT**, `/api/overview` **TIMEOUT** |
| 50051 | 5× **OPEN** | — |

**Classificação 8081 pós-change:** não **OPEN**; comportamento consistente com **filtragem na borda** (TIMEOUT na sonda — não confundido isoladamente com “prova absoluta”, mas **contraste antes OPEN / depois TIMEOUT** confirma efeito da remediação).

Logs completos: anexo nos artefatos de sessão ai-memory (sondas 17:05–17:08 UTC).

---

## 7. Saúde das aplicações (HTTPS)

| App | Antes | Depois |
| --- | --- | --- |
| STT Flow | **200** | **200** |
| NexoSign | **200** | **200** |
| Nexo Assist | **200** | **200** |

---

## 8. Saúde do agente

| Momento | `servers_health` |
| --- | --- |
| Baseline | `ok`, latency **4 ms** |
| Pós-remediação | `ok`, latency **4 ms** |

**50051** permanece **OPEN** externamente; agente **operacional**.

---

## 9. Evidências

| Tipo | Detalhe |
| --- | --- |
| Regra removida | **792228** — TCP 8081 accept any |
| API firewall | `vps_firewall_get` antes/depois |
| Sondas | TCP + HTTP admin + HTTPS health (timestamps UTC no corpo §6) |
| Escopo respeitado | Sem Docker, Traefik, DNS, outras regras |

---

## 10. Pendências e riscos residuais

| Item | Notas |
| --- | --- |
| Publish Docker **8081:8081** | **Ainda presente** no host — acesso **local/LAN** ou via **IPv6** não sondado nesta execução |
| UFW / iptables | **Não verificado** |
| Dashboard no host | Acessível via **console/túnel SSH** se bind `0.0.0.0` — **P1** bind `127.0.0.1` opcional (plano 2E) |
| Rollback | **Não executado** — recriar regra só com autorização |

---

## 11. Conclusão

A **Alternativa A** do plano 2E foi executada conforme autorização: exclusão da regra **792228** e sincronização do firewall **229611**. A exposição **pública** do dashboard Traefik na porta **8081** deixou de ser observável a partir do auditor externo; serviços **80/443**, APIs Connexto e agente **50051** permaneceram saudáveis.

**Rollback (se autorizado futuramente):** `vps_firewall_create-rule` TCP **8081** any/any + sync — novo rule ID pode diferir de **792228**.
