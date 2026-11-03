# Connexto Security Baseline — Hostinger Firewall TCP 5432

**Data:** 2026-11-03  
**Sessão:** Bloqueio firewall Hostinger — Outcoders PostgreSQL  
**VPS:** ID **1462450**, IPv4 **147.79.81.2**, hostname `srv1462450.hstgr.cloud`  
**Firewall:** `production`, ID **229611**  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Escopo:** remoção da regra TCP 5432 apenas. **Nenhuma alteração Docker/containers.**

---

## 1. Resumo executivo

| Critério | Resultado |
| --- | --- |
| Regra permissiva removida na API | **Sim** — regra **857627** ausente após operação |
| API confirma estado posterior | **Sim** — `is_synced: true`, 6 regras accept restantes |
| Outra regra accept TCP 5432 | **Não identificada** |
| Sonda externa TCP 5432 | **Ainda OPEN** (5 tentativas + intervalo ~25 s) |
| Classificação | **Parcialmente validada** — camada Hostinger corrigida; exposição residual provável via **publicação Docker `5432:5432`** (não alterada nesta etapa) |

---

## 2. Estado anterior (pré-alteração)

**Consultas:** `vps_virtual-machines_get` (1462450), `vps_firewall_list`, `vps_firewall_get` (229611) — **2026-11-03 ~16:37 UTC**.

| Campo | Valor |
| --- | --- |
| VPS state | `running`, `firewall_group_id`: 229611 |
| Firewall `is_synced` (list) | `true` (antes do delete) |

**Regras accept (7):**

| Rule ID | Protocol | Port | Source | Source detail |
| --- | --- | --- | --- | --- |
| 792201 | TCP | 80 | any | any |
| 792202 | TCP | 443 | any | any |
| 792203 | TCP | 50052 | any | any |
| 792204 | TCP | 22 | any | any |
| 792227 | TCP | 50051 | any | any |
| 792228 | TCP | 8081 | any | any |
| **857627** | **TCP** | **5432** | **any** | **any** |

Nenhuma outra regra na lista referenciava porta **5432** ou protocolo preset **PostgreSQL**.

---

## 3. Operação executada (MCP Hostinger)

| Ordem | Operação | Parâmetros | Resposta API |
| --- | --- | --- | --- |
| 1 | `vps_firewall_delete-rule` | `firewallId`: 229611, `ruleId`: 857627 | `{"message":"Request accepted"}` |
| 2 | `vps_firewall_sync-to-all-assigned-v-ms` | `firewallId`: 229611 | `{"message":"Request accepted"}` |

**Impacto:** menor escopo disponível — exclusão da regra, sem substituição, sem alteração das demais portas.

Após delete, `vps_firewall_get` passou a reportar `is_synced: false` até a sincronização; após sync, `is_synced: true`.

---

## 4. Estado posterior (API)

**Consultas:** `vps_firewall_list`, `vps_firewall_get` — **2026-11-03 16:37:35Z** (`updated_at`).

**Regras accept restantes (6):** 792201, 792202, 792203, 792204, 792227, 792228 — mesmas portas 22, 80, 443, 8081, 50051, 50052.

**Regra 857627:** **ausente**.

**Varredura equivalente:** nenhuma regra com `port` **5432** ou accept genérico cobrindo 5432.

---

## 5. Sondas externas TCP 5432

| UTC | Origem | Alvo | Método | Resultado |
| --- | --- | --- | --- | --- |
| 2026-11-03T16:37:34Z | host `RAFAEL` (WSL auditor) | 147.79.81.2:5432 | `bash /dev/tcp` + timeout 3s | **OPEN** |
| 2026-11-03T16:37:39Z – 16:38:04Z | idem | idem | 5 repetições (intervalo 5 s) | **OPEN** (todas) |

**Interpretação (sem alterar Docker nesta etapa):**

- A camada **Hostinger firewall** deixou de declarar accept público para 5432.
- A sonda ainda estabelece TCP — coerente com evidência prévia de **publish Docker `5432:5432`** no Outcoders (FlowDeploy MCP / relatório script validation).
- **Não** foram modificados UFW/iptables/nft no host (fora de escopo e sem shell).

---

## 6. Preservação da arquitetura

Confirmado: nenhum `containers_*`, `docker rm/run`, UFW, iptables, nftables, Traefik, agent, Redis, MinIO ou volumes tocados nesta sessão.

Comunicação interna app → `postgres` na rede `paasdeploy` **não** foi alvo desta operação.

---

## 7. Riscos residuais

| Risco | Nota |
| --- | --- |
| PostgreSQL ainda publicado no host Docker | Sonda **OPEN** — requer `--step postgres` do script de hardening (autorização separada) |
| Propagação firewall | Sync API `is_synced: true`; sonda não refletiu fechamento — reforça hipótese Docker bind |
| Rollback firewall | Recriar accept 5432 via `vps_firewall_create-rule` (não executado) |

---

## 8. Próxima ação recomendada

1. **Autorização explícita** para remediação Docker (script `outcoders-perimeter-hardening.sh --backup-only` + `--step postgres` …) **ou** validação read-only no host (`docker inspect` PortBindings) via console hPanel/SSH.  
2. Após hardening Docker, repetir sonda externa 5432.  
3. Manter regra Hostinger **sem** accept 5432 (estado atual desejado na borda).

---

## 9. Referências ai-memory

- Sessão prévia: `sessions/connexto-outcoders-script-validation-2026-11-03.md`  
- Relatório script: `reports/connexto-security-baseline-outcoders-script-validation-2026-11-03.md`

---

**Fim — aguardando autorização para próxima etapa (hardening Docker ou diagnóstico host).**
