# Connexto Security Baseline — Exposição Residual Traefik (8081, Fase 2G)

**Data:** 2026-11-03  
**Sessão:** `connexto-traefik-residual-exposure-audit-2026-11-03`  
**VPS Outcoders:** **147.79.81.2** / IPv6 **`2a02:4780:14:da90::1`** (VM **1462450**)  
**Firewall:** `production` — ID **229611**  
**Agente:** **193d98b5-2e29-4d70-b8ba-d00568b9c88a**  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Modo:** auditoria **read-only** — produção inalterada.

---

## 1. Resumo executivo

| Camada | Classificação | Síntese |
| --- | --- | --- |
| **Firewall Hostinger (IPv4)** | **CONFIRMADO BLOQUEADO** | Regra **792228** ausente; **nenhuma** regra TCP **8081**; `is_synced: true` |
| **Sondas IPv4 externas** | **SEM EXPOSIÇÃO OBSERVADA** | 5× **TIMEOUT** TCP; HTTP admin **TIMEOUT** (timeout ≠ prova absoluta, mas coerente com borda) |
| **IPv6** | **INCONCLUSIVO** | VPS tem IPv6 global; sondas desta estação (WSL) falharam por **sem rota IPv6** — não prova bloqueio nem exposição |
| **UFW / iptables / nft** | **INCONCLUSIVO** | SSH **`Permission denied (publickey)`** — comandos não executados |
| **Docker bind / listeners** | **INCONCLUSIVO** | Publish **8081:8081** confirmado (MCP); **HostIp** / `0.0.0.0` / `::` **não verificável** (`containers_get` remoto **404**) |
| **Regressão 80/443/50051 + apps + agente** | **OK** | 5× **OPEN**; HTTPS **200**; `servers_health` **ok** |

**Conclusão:** a **borda Hostinger IPv4** e as **sondas IPv4** indicam que o dashboard **não está acessível da internet** pelo caminho testado. Permanece **defense-in-depth pendente** no host (publish Docker + bind + UFW + IPv6 não auditados no SO).

---

## 2. Firewall Hostinger (229611)

**Ferramenta:** `vps_firewall_get` — **2026-11-03 ~17:10 UTC**.

| Verificação | Resultado |
| --- | --- |
| Regra **792228** | **Ausente** |
| Outra regra TCP **8081** | **Nenhuma** |
| `is_synced` | **true** |
| `updated_at` | 2026-11-03T17:06:38Z (pós P0-A) |

**Regras accept atuais (5):**

| ID | Protocol | Port | Source |
| --- | --- | --- | --- |
| 792201 | TCP | 80 | any / any |
| 792202 | TCP | 443 | any / any |
| 792203 | TCP | 50052 | any / any |
| 792204 | TCP | 22 | any / any |
| 792227 | TCP | 50051 | any / any |

**Política implícita:** documentação Hostinger — **drop incoming** exceto accepts explícitos.

**Regras IPv6 na API:** resposta **não separa** IPv4/IPv6 por regra; portas listadas aplicam-se ao modelo do produto **sem metadado IPv6 dedicado** nesta consulta → **INCONCLUSIVO** para política IPv6 específica na cloud.

---

## 3. Resultados IPv4

**Origem:** WSL auditor · **Timeout:** 3 s · **Intervalo:** 5 s · **5 tentativas** (TCP).

| UTC (exemplos) | Alvo | Resultado |
| --- | --- | --- |
| 2026-11-03T17:10:54Z – 17:11:26Z | `147.79.81.2:8081` | **TIMEOUT** (5/5) |
| 2026-11-03T17:11:29Z | `http://…:8081/dashboard/` | **TIMEOUT** |
| 2026-11-03T17:11:37Z | `http://…:8081/api/overview` | **TIMEOUT** |

**Classificação:** **SEM EXPOSIÇÃO OBSERVADA** (caminho IPv4 internet → VPS). Não reclassificar TIMEOUT isolado como **CONFIRMADO BLOQUEADO** em todas as camadas — apenas **borda + teste externo IPv4** alinhados.

---

## 4. Resultados IPv6

**Endereço global (Hostinger `vps_virtual-machines_get`):** **`2a02:4780:14:da90::1`**

| Verificação | Resultado |
| --- | --- |
| Sondas TCP `[2a02:4780:14:da90::1]:8081` (5×) | **ERROR:OSError** imediato (~0 s) |
| Sondas 80/443/50051 IPv6 (1× cada) | **ERROR:OSError** |
| Listener IPv6 no host (`ss -ln`) | **Não executado** (sem SSH) |
| Docker publish IPv6 | **Não verificável** sem inspect |

**Interpretação:** a estação de auditoria **não possui conectividade IPv6** utilizável até o VPS (comum em WSL/ISP). **Não** concluir ausência de exposição IPv6 nem confirmar bloqueio.

**Classificação IPv6 8081:** **INCONCLUSIVO** — recomendar sonda a partir de host **com IPv6** (console Hostinger outbound, serviço externo IPv6-only, ou `curl -6` de outra rede).

---

## 5. Estado UFW

| Item | Status |
| --- | --- |
| `ufw status verbose` | **Não executado** |
| Motivo | `ssh paasdeploy@147.79.81.2` → **Permission denied (publickey,password)** |

**Classificação:** **INCONCLUSIVO**. Risco teórico: UFW **allow 8081** + bypass local; **não evidenciado** nesta fase.

---

## 6. Estado iptables / nftables

Comandos **`iptables -S`**, **`ip6tables -S`**, **`nft list ruleset`** — **não executados** (mesma limitação SSH).

**Classificação:** **INCONCLUSIVO**.

---

## 7. Bind Docker (Traefik)

**Fonte:** FlowDeploy MCP `containers_list` (Outcoders) — **2026-11-03 ~17:10 UTC**.

| Campo | Valor |
| --- | --- |
| Container | `traefik` (`f869738237c2`) |
| Imagem | `traefik:latest` (**v3.6.9**) |
| Redes | **`paasdeploy`** |
| Publish MCP | **8081 → 8081** (TCP), também 80, 443, 50051 |
| **HostIp** | **Omitido** pelo MCP |
| `containers_get` remoto | **404** Container not found |
| NetworkMode / HostConfig | **Não disponível** |

**Hipótese usual (não confirmada):** `-p 8081:8081` → bind **`0.0.0.0:8081`** e possivelmente **`[::]:8081`** no host.

**Classificação bind:** **INCONCLUSIVO** para endereço exato; **CONFIRMADO** que a **publicação host** da porta **8081** **continua declarada** no inventário Docker.

**Impacto:** acesso **local** (console Hostinger, LAN, túnel SSH) ao dashboard **pode** persistir mesmo com borda IPv4 bloqueada.

---

## 8. Regressão

### TCP IPv4 (5× cada, timeout 3 s)

| Porta | Resultado |
| --- | --- |
| **80** | 5× **OPEN** |
| **443** | 5× **OPEN** |
| **50051** | 5× **OPEN** |

### HTTPS health

| App | Resultado |
| --- | --- |
| STT Flow | **HTTP 200** |
| NexoSign | **HTTP 200** |
| Nexo Assist | **HTTP 200** |

### FlowDeploy Agent

`servers_health` → **`status: ok`**, **`latencyMs: 4`**.

**Regressão:** **nenhuma** observada nos testes executados.

---

## 9. Limitações

| Limitação | Verificações afetadas |
| --- | --- |
| SSH indisponível desta estação | UFW, iptables, nft, `ss -lntup`, `docker inspect` |
| MCP sem inspect remoto | HostIp, NetworkMode, listeners |
| WSL sem IPv6 end-to-end | Sondas IPv6 |
| API firewall sem dimensão IPv6 explícita | Política cloud IPv6 |
| TIMEOUT ≠ prova absoluta de filtro | Interpretação conservadora exigida pelo brief |

---

## 10. Riscos residuais

1. **Publish Docker 8081:8081** no host — superfície **local/LAN** e possível **IPv6** se firewall cloud/host permissivos.  
2. **IPv6** — **não testado** de origem com conectividade real.  
3. **UFW/host firewall** — desconhecido; poderia **allow 8081** independentemente da cloud (ou restringir — não verificado).  
4. **Operador via console Hostinger** — acesso local ao dashboard **não** é risco de internet, mas é superfície admin.  
5. **Regra 8081 recriada por erro** — mitigado por monitorar `vps_firewall_get` (atualmente OK).

---

## 11. Recomendações priorizadas

| P | Ação | Objetivo |
| --- | --- | --- |
| **P1** | Sonda IPv6 **8081** de origem com IPv6 funcional | Fechar lacuna **INCONCLUSIVO** |
| **P2** | No host (console): `ss -lntup \| grep 8081` + `docker inspect traefik` | Confirmar **0.0.0.0** vs **127.0.0.1** / **::** |
| **P3** | Bind **`127.0.0.1:8081:8081`** (autorização + plano de recriação) | Defense-in-depth sem depender só da cloud |
| **P4** | Auditar **UFW** / **nft** no console | Detectar allow 8081 local |
| **P5** | Monitoramento periódico `vps_firewall_get` (regra 8081 ausente) | Anti-regressão config |

**Não executado nesta fase** (conforme restrições).

---

## 12. Conclusão

Após P0-A, a porta administrativa **8081** permanece **protegida na borda IPv4 Hostinger** (**CONFIRMADO BLOQUEADO** por política) e **sem resposta observável** nas sondas IPv4 externas (**SEM EXPOSIÇÃO OBSERVADA**). Camadas **host (bind, UFW, listeners)** e **IPv6** ficam **INCONCLUSIVAS** por limitação de acesso — não indicam exposição, mas **não** eliminam risco residual documentado no plano 2E **P1**.

Serviços públicos (**80/443**), **agente 50051** e **APIs Connexto** permanecem **operacionais**.

**Remediação adicional:** aguardar autorização explícita (bind local / endurecimento IPv6 / auditoria host).

---

## Ferramentas utilizadas

| Ferramenta | Uso |
| --- | --- |
| Hostinger MCP | `vps_firewall_get`, `vps_virtual-machines_get` |
| FlowDeploy MCP | `containers_list`, `containers_get` (falha), `servers_health` |
| Python 3 (WSL) | Sondas TCP IPv4/IPv6, HTTP admin, HTTPS health |
| SSH (tentativa) | Diagnóstico — negado |
