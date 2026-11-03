# Connexto Security Baseline — Auditoria Traefik (Outcoders, Fase 2D)

**Data:** 2026-11-03  
**Sessão:** `connexto-security-baseline-traefik-audit-2026-11-03`  
**VPS:** **147.79.81.2** (Hostinger **1462450**, FlowDeploy agent **193d98b5-2e29-4d70-b8ba-d00568b9c88a**)  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Modo:** auditoria **read-only** — produção inalterada.

---

## 1. Resumo executivo

| Tema | Conclusão |
| --- | --- |
| **Edge HTTP/HTTPS (80/443)** | Publicação Docker + firewall **accept** + sondas **OPEN** — **intencional** para APIs públicas |
| **Dashboard / API Traefik (8081)** | **Exposto na internet** (firewall + TCP + HTTP **200** em `/dashboard/` e `/api/overview`) **sem autenticação observada** |
| **gRPC agente (50051)** | **Exposto** (firewall + TCP **OPEN**) — **necessário** ao FlowDeploy; **mTLS não verificado** nesta fase |
| **Routers Connexto** | NexoSign, STT Flow, Nexo Assist com **TLS + letsencrypt**; health HTTPS **200** |
| **Config estática no host** | Arquivo **`/opt/traefik/traefik.yml`** montado no container — **conteúdo não lido** (sem SSH) |
| **Remediação** | **Não executada** — aguardar autorização explícita |

**Achado principal:** exposição **pública não autenticada** do painel administrativo Traefik na porta **8081** (severidade **CRITICAL**).

---

## 2. Inventário Traefik

**Fonte:** FlowDeploy MCP `containers_list` (`server_id` = Outcoders), **~16:56 UTC**.

| Campo | Valor |
| --- | --- |
| Container | `traefik` (`f869738237c2`) |
| Imagem | `traefik:latest` (label **v3.6.9**) |
| Estado | `running` — `Up 3 days` |
| Redes | **`paasdeploy`** |
| Mounts | `/opt/traefik/traefik.yml` → `/etc/traefik/traefik.yml` (ro); `/opt/traefik/letsencrypt` → `/letsencrypt`; Docker socket (ro) |
| Labels Traefik (routers) | **Nenhum** no container Traefik (config via arquivo + providers Docker) |
| EntryPoints / args / health | **Não verificável** sem `inspect` / leitura do YAML no host |

**Referência de repositório (não prova produção):** `deploy/traefik/traefik.yml` define `web` (:80), `websecure` (:443), `grpc` (:50051), `traefik` (:8081), `api.dashboard: true`, `api.insecure: false`, provider Docker rede `paasdeploy`, ACME `letsencrypt`.

**Divergência observada:** compose de referência usa `traefik:v3.2` e path ACME `/etc/traefik/acme.json`; produção usa **`latest` (3.6.9)** e volume **`/opt/traefik/letsencrypt`**.

---

## 3. Portas, publicação Docker e firewall

### 3.1 Publicação Docker (MCP)

| Porta container | Porta host (MCP) | Finalidade esperada |
| --- | --- | --- |
| 80 | 80 | HTTP → redirect HTTPS (esperado) |
| 443 | 443 | HTTPS público |
| 8081 | 8081 | EntryPoint `traefik` / dashboard |
| 50051 | 50051 | EntryPoint `grpc` / gRPC agente |

**HostIp:** não exposto pelo MCP (**não verificável**; hipótese usual `0.0.0.0` quando não `127.0.0.1:`).

### 3.2 Firewall Hostinger `production` (229611)

**Ferramentas:** `vps_firewall_get`, `vps_virtual-machines_get` — **~16:54 UTC**.

| Verificação | Resultado |
| --- | --- |
| VPS **1462450** → firewall | **229611** |
| `is_synced` | **true** |
| Regras **accept** (TCP, source **any**) | **22**, **80**, **443**, **8081**, **50051**, **50052** |
| Regras **9000/9001/6379/5432** | **Ausentes** (alinhado Fases 2B/2C) |

**Interpretação:** 80/443/8081/50051 estão **explicitamente permitidos** na borda Hostinger, não apenas publicados no Docker.

---

## 4. Dashboard e API administrativa

| Verificação | Evidência | Resultado |
| --- | --- | --- |
| Dashboard habilitado | Resposta HTTP em `:8081/dashboard/` | **Sim** (HTML Traefik) |
| `api.insecure` | Não lido no host; acesso via `:8081` | **Comportamento compatível com API no entryPoint `traefik`**, não com `:8080` insecure |
| Porta **8081** publicada | MCP + firewall | **Sim** |
| Acesso externo | Sonda TCP **OPEN** + GET sem credenciais | **Sim** |
| Autenticação / IP allowlist | GET **200** em `/dashboard/` e `/api/overview` | **Não observada** |
| Router HTTP público para dashboard | Routers Connexto apontam para apps, não `api@internal` no inventário MCP Outcoders | **Dashboard via entryPoint dedicado :8081**, não via Host rule |

**Trecho de evidência (sonda, sem credenciais):**

- `http://147.79.81.2:8081/dashboard/` → **HTTP 200** (HTML dashboard).
- `http://147.79.81.2:8081/api/overview` → **HTTP 200** (JSON agregado: 6 routers HTTP, 6 services, middlewares).

**Risco:** reconhecimento completo da topologia (hosts, serviços, middlewares) e superfície para abuso de configuração se combinado com outras falhas.

---

## 5. Routers, services e middlewares (MCP labels)

Inventário **Outcoders** — apenas containers com `traefik.enable=true` no agente remoto.

### 5.1 HTTP routers

| Router (label) | Host rule | TLS | Cert resolver | Service port | Público intencional |
| --- | --- | --- | --- | --- | --- |
| `connexto-stt-flow` | `api.sstflow.connexto.com.br` | sim | letsencrypt | 3000 | **Sim** (API) |
| `connexto-digital-signer-api` | `api.nexosign.com.br` | sim | letsencrypt | 3000 | **Sim** |
| `connexto-digital-signer-api-1` | `api-signer.connexto.com.br` | sim | letsencrypt | 3000 | **Sim** |
| `connexto-nexo-assist-api` | `api-nexo-assist.connexto.com.br` | sim | letsencrypt | 3000 | **Sim** |

**EntryPoints:** labels não declaram `entrypoints` — Traefik usa defaults do arquivo estático (**não verificado**; comportamento HTTPS **200** indica `websecure`).

**Middlewares nas apps Connexto:** **nenhum** label `traefik.http.middlewares.*` (sem HSTS/headers/rate limit/BasicAuth no provider Docker).

### 5.2 TCP / gRPC (FlowDeploy — referência control plane)

No inventário **local** do control plane (fora do escopo IP Outcoders, documentado para comparação), labels incluem:

- `traefik.tcp.routers.*-grpc.entrypoints=grpc`
- `traefik.tcp.routers.*-grpc.tls.passthrough=true`
- `loadbalancer.server.port=50051`

**Outcoders:** container Traefik publica **50051**; validação de **passthrough/mTLS** no host Outcoders **não realizada** (sem inspect TLS handshake detalhado).

### 5.3 Serviços internos indevidamente publicados via Traefik

**Não identificado** router Traefik para postgres/redis/minio. Risco residual permanece via **publish Docker direto** (Fases 2A–2C), não via Traefik.

### 5.4 Validação HTTPS (read-only)

| App | URL | HTTP |
| --- | --- | --- |
| STT Flow | `https://api.sstflow.connexto.com.br/health` | **200** |
| NexoSign | `https://api.nexosign.com.br/digital-signer/v1/health/live` | **200** |
| NexoSign (alt) | `https://api-signer.connexto.com.br/digital-signer/v1/health/live` | **200** |
| Nexo Assist | `https://api-nexo-assist.connexto.com.br/health/live` | **200** |

**Nota DNS:** `api-deploy.connexto.com.br` resolve **191.252.203.58** (control plane), **não** 147.79.81.2 — fora do Traefik Outcoders auditado aqui.

---

## 6. TLS e certificados

| Item | Status |
| --- | --- |
| TLS nos routers Connexto | **Confirmado** (labels + HTTPS OK) |
| ACME / renovação | **Indício** (`tls.certresolver=letsencrypt`, mount `/opt/traefik/letsencrypt`) |
| Validade / expiração | **Não verificável** sem leitura de certs ou `openssl s_client` por host |
| TLS mínimo (versões/ciphers) | **Não verificável** |
| Redirect HTTP→HTTPS | **Esperado** pelo YAML de referência; **não confirmado** no arquivo de produção |
| Chaves privadas expostas | **Não observado** nesta auditoria |

---

## 7. Middlewares de segurança

| Controle | Connexto apps (Outcoders) | Observação |
| --- | --- | --- |
| HSTS | **Ausente** nos labels | MCP FlowDeploy control plane usa HSTS no MCP; apps Connexto **não** |
| Security headers (nosniff, etc.) | **Ausente** | INFO/LOW conforme superfície |
| Rate limiting | **Ausente** | INFO |
| BasicAuth / ForwardAuth | **Ausente** nas APIs públicas | Esperado para APIs; dashboard **8081** deveria ter restrição |
| IP restriction (admin) | **Ausente** em **8081** | Ligado ao achado CRITICAL |

---

## 8. Comunicação FlowDeploy Agent

| Item | Evidência |
| --- | --- |
| Porta host | **50051** publicada (MCP) |
| Firewall | **Accept** TCP **50051** from **any** (regra **792227**) |
| Sonda externa | **5× OPEN** (timeout 3 s) |
| EntryPoint | **grpc** (:50051) no YAML de referência |
| TLS/mTLS | **Não verificado** end-to-end; desenho esperado: **TLS passthrough** + mTLS no backend/agent (**preservar** em qualquer remediação) |
| Interrupção do agente | **Nenhuma** ação destrutiva executada |

**Comparação:** regra **50052** também accept (canal agente alternativo / outro serviço) — **não sondada** nesta fase.

---

## 9. Sondas externas

**Origem:** estação auditor (WSL) → **147.79.81.2**  
**Timeout TCP:** 3 s · **Intervalo:** 5 s · **5 tentativas/porta**

| Porta | Resultado (5 tentativas) | Classificação |
| --- | --- | --- |
| **80** | OPEN | Esperado |
| **443** | OPEN | Esperado |
| **8081** | OPEN | **Admin exposto** |
| **50051** | OPEN | Operacional (gRPC) |

**Limitação:** FILTERED/TIMEOUT **não** aplicável aqui; todas **OPEN**. CLOSED não observado nas portas testadas.

---

## 10. Achados classificados

### FIND-2D-01 — **CRITICAL**

| Campo | Detalhe |
| --- | --- |
| **Evidência** | Firewall accept **8081**; TCP OPEN; `GET http://147.79.81.2:8081/dashboard/` **200**; `GET …/api/overview` **200** |
| **Ativo** | Traefik Outcoders + firewall Hostinger |
| **Impacto** | Exposição administrativa completa (mapa de routers/serviços); facilita ataques direcionados |
| **Probabilidade** | **Alta** (acesso trivial a partir da internet) |
| **Recomendação** | Remover accept **8081** no firewall **e/ou** bind `127.0.0.1:8081` **e/ou** BasicAuth + IP allowlist; desabilitar dashboard em produção se não necessário |
| **Risco operacional da correção** | **Médio** — operadores perdem acesso remoto direto ao dashboard (mitigável via VPN/SSH tunnel) |
| **Validação pós-correção** | Sonda **8081** → CLOSED/FILTERED ou **401/403**; dashboard acessível apenas via canal restrito |

### FIND-2D-02 — **HIGH**

| Campo | Detalhe |
| --- | --- |
| **Evidência** | API JSON **overview** acessível sem auth na mesma porta |
| **Ativo** | Traefik API (`entryPoint traefik`) |
| **Impacto** | Vazamento de metadados operacionais |
| **Probabilidade** | **Alta** |
| **Recomendação** | Mesmo pacote do FIND-2D-01; considerar `api.dashboard=false` se não houver uso |
| **Risco operacional** | Baixo se dashboard não for usado em prod |
| **Validação** | `/api/overview` inacessível externamente |

### FIND-2D-03 — **MEDIUM**

| Campo | Detalhe |
| --- | --- |
| **Evidência** | Publish Docker **8081:8081** + regra cloud |
| **Ativo** | Docker + Hostinger |
| **Impacto** | Dupla exposição (defesa em profundidade fraca) |
| **Probabilidade** | **Alta** (já materializado) |
| **Recomendação** | Defense-in-depth alinhada ao FIND-2D-01 |
| **Risco operacional** | Baixo |
| **Validação** | `containers_list` sem public host 8081 |

### FIND-2D-04 — **INFO** (aceitação operacional)

| Campo | Detalhe |
| --- | --- |
| **Evidência** | **50051** OPEN + firewall accept |
| **Ativo** | FlowDeploy agent gRPC |
| **Impacto** | Superfície de ataque **necessária**; mitigada por **mTLS** se corretamente configurado |
| **Probabilidade** | Depende de config TLS (**não verificada**) |
| **Recomendação** | **Não fechar** sem replanejar agente; auditar mTLS/PKI em fase dedicada; manter firewall o mais restritivo possível (IPs do control plane) se arquitetura permitir |
| **Risco operacional da correção** | **Alto** se fechar indiscriminadamente |
| **Validação** | Agent **online** + handshake mTLS documentado |

### FIND-2D-05 — **LOW**

| Campo | Detalhe |
| --- | --- |
| **Evidência** | Apps com **hostPort** 3002/3004/3005 **e** Traefik |
| **Ativo** | NexoSign, STT, Nexo Assist |
| **Impacto** | Bypass de Traefik se portas abertas no firewall |
| **Probabilidade** | **Baixa hoje** (sem regras Hostinger para 3002–3005; sondas não executadas nesta fase) |
| **Recomendação** | Remover `hostPort` via redeploy (Etapa C baseline anterior) |
| **Risco operacional** | Médio (requer deploy) |
| **Validação** | MCP sem `publicPort` nas APIs |

### FIND-2D-06 — **INFO**

| Campo | Detalhe |
| --- | --- |
| **Evidência** | Imagem **`traefik:latest`** (3.6.9) vs pin `v3.2` no repo |
| **Impacto** | Drift de versão / surpresas de upgrade |
| **Recomendação** | Pin de versão e changelog |
| **Risco operacional** | Baixo |

---

## 11. Riscos residuais

1. **Dashboard 8081** — risco **ativo** e confirmado externamente.  
2. **gRPC 50051** — exposição **intencional**; profundidade de **mTLS** desconhecida.  
3. **Publish Docker dados** (5432/6379/9000) — fora do Traefik, tratado em fases anteriores.  
4. **Conteúdo real `/opt/traefik/traefik.yml`** — não auditado byte-a-byte.  
5. **UFW/iptables locais** — não verificados (SSH indisponível).

---

## 12. Recomendações priorizadas

| Prioridade | Ação | Fase sugerida |
| --- | --- | --- |
| **P0** | Restringir **8081** (firewall + bind + auth) | Remediação autorizada |
| **P1** | Confirmar **mTLS** agente em **50051**; restringir source no firewall se IPs fixos | Auditoria PKI / rede |
| **P2** | Remover **hostPort** apps 3002–3005 | Deploy FlowDeploy |
| **P3** | Middlewares HSTS/headers nas APIs | Hardening app |
| **P4** | Pin versão Traefik | Manutenção |

---

## 13. Limitações e pendências

| Limitação | Motivo |
| --- | --- |
| Leitura `/opt/traefik/traefik.yml` no VPS | SSH **Permission denied (publickey)** desta estação |
| `docker inspect` / `HostIp` | MCP `containers_get` remoto **404** |
| Certificados (expiração, cadeia) | Sem `openssl`/arquivos no host |
| Sondas **3002–3005** | Fora do escopo explícito §8 (opcional follow-up) |
| UFW/nftables | Sem shell no host |
| Handshake TLS **50051** | Não executado (read-only; evitar probing invasivo) |

---

## 14. Ferramentas e comandos

| Ferramenta | Uso |
| --- | --- |
| FlowDeploy MCP | `containers_list` (Outcoders), inventário labels |
| Hostinger MCP | `vps_firewall_get` (229611), `vps_virtual-machines_get` (1462450) |
| Python 3 (WSL) | Sondas TCP 80/443/8081/50051; GET HTTPS apps; GET dashboard **sem credenciais** |

**Remediação:** **não executada**. Aguardar autorização explícita.
