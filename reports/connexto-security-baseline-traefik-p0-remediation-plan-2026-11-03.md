# Connexto Security Baseline — Plano P0: Dashboard Traefik (8081)

**Data:** 2026-11-03  
**Fase:** **2E** (planejamento — **nenhuma alteração executada**)  
**VPS Outcoders:** **147.79.81.2** (Hostinger VM **1462450**)  
**Firewall:** `production` — ID **229611**  
**Agente FlowDeploy:** **193d98b5-2e29-4d70-b8ba-d00568b9c88a**  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Referência:** Fase 2D — `reports/connexto-security-baseline-traefik-audit-2026-11-03.md`

---

## 1. Resumo executivo

| Item | Conclusão |
| --- | --- |
| **Problema** | Dashboard e API Traefik em **8081** acessíveis da internet **sem autenticação** (HTTP 200 em `/dashboard/` e `/api/overview`) |
| **Causa imediata na borda** | Regra Hostinger **792228** — accept **TCP 8081** de **qualquer origem** |
| **Contribuinte local** | Publish Docker **8081:8081** no container `traefik` (MCP) |
| **Solução recomendada (P0)** | **Alternativa A** — remover **somente** a regra **792228** e **sincronizar** o firewall; **não** recriar Traefik nesta etapa |
| **Justificativa** | Mesmo padrão observado em **6379/9000** (publish Docker **sem** regra cloud → sonda **FILTERED**); **8081** só ficou **OPEN** com regra **792228** presente |
| **Risco operacional** | **Baixo** para APIs **80/443** e agente **50051**; perda de acesso remoto direto ao dashboard (aceitável; ver Alternativa C) |
| **Execução** | **Aguardando autorização explícita** — este documento é o roteiro |

---

## 2. Evidências que justificam a correção

| Evidência | Fonte | Timestamp (UTC) |
| --- | --- | --- |
| TCP **8081 OPEN** (5×) | Fase 2D — sonda WSL | 2026-11-03 ~16:55 |
| `GET http://147.79.81.2:8081/dashboard/` → **200** | Fase 2D | idem |
| `GET http://147.79.81.2:8081/api/overview` → **200** | Fase 2D | idem |
| Regra accept **8081** / **any** | `vps_firewall_get` (229611) | 2026-11-03 ~19:01 (refresh planejamento) |
| Publish **8081:8081** | FlowDeploy MCP `containers_list` (Outcoders) | idem |
| Dashboard **não** em **80/443** (paths `/dashboard/` → **404**) | Sonda read-only planejamento 2E | 2026-11-03 |
| APIs Connexto **HTTPS 200** | Fase 2D | idem |

**Política padrão Hostinger (documentação API):** firewall **drop all incoming** até regras **accept** explícitas — confirmado indiretamente pelo conjunto finito de portas abertas.

---

## 3. Mecanismo de exposição (investigação §1)

### 3.1 Firewall Hostinger

| Campo | Valor |
| --- | --- |
| **Firewall ID** | **229611** (`production`) |
| **VPS associado** | **1462450** → `firewall_group_id` **229611** |
| **`is_synced`** | **true** (consulta refresh 2E) |
| **Regra TCP 8081** | **ID 792228** — `action: accept`, `protocol: TCP`, `port: "8081"`, `source: any`, `source_detail: any` |
| **Origem permitida** | **Qualquer** (`any` / `any`) |
| **Outras regras accept (preservar)** | **792201** (80), **792202** (443), **792204** (22), **792227** (50051), **792203** (50052) |

**Nenhuma** outra regra listada cobre **8081**.

### 3.2 Docker

| Item | Valor |
| --- | --- |
| Container | `traefik` (`f869738237c2`) |
| Imagem | `traefik:latest` (**v3.6.9**) |
| Publish MCP | **8081 → 8081** (TCP), além de 80, 443, 50051 |
| **HostIp** | Não exposto pelo MCP (hipótese **0.0.0.0** — **não confirmado**) |
| Dependência operacional externa | **Não identificada** — dashboard servido no **entryPoint `traefik` (:8081)**, não via routers **80/443** |

### 3.3 Dashboard via 80 ou 443

| Teste (read-only) | Resultado |
| --- | --- |
| `http://147.79.81.2/dashboard/` | **404** |
| `https://147.79.81.2/dashboard/` | **404** |
| `https://api.sstflow.connexto.com.br/dashboard/` | **404** |

**Conclusão:** exposição administrativa observada está **acoplada à porta 8081**, não a rotas HTTP públicas nas apps.

### 3.4 Administração alternativa (sem 8081 público)

| Canal | Viabilidade | Notas |
| --- | --- | --- |
| **Console Hostinger** (VNC/terminal web) | Alta | Já usado no baseline quando SSH falha |
| **SSH + túnel** (`paasdeploy@147.79.81.2`) | Média | SSH **negado** desta estação; pode funcionar com chave correta no operador |
| **Túnel para 127.0.0.1:8081** | Alta após bind local (Fase B) | Não implementar agora |
| **FlowDeploy MCP** | Parcial | Inventário/logs; **não** substitui dashboard Traefik |

---

## 4. Alternativas comparadas

### Alternativa A — Firewall Hostinger (remover accept 8081)

| Prós | Contras |
| --- | --- |
| Alteração **mínima**, **sem** restart Traefik | Publish Docker **8081:8081** permanece no host |
| Precedente validado (remoção regra **5432** / **857627**) | Se existir **UFW** permissivo local, cenário residual ( **não verificado** ) |
| **Baixo** risco de indisponibilidade **80/443/50051** | IPv6 (**2a02:4780:…**) — regras consultadas são IPv4-oriented; **validar sonda v6** pós-execução se aplicável |
| Alinhado à preferência do responsável | Não remove superfície em **LAN/host** — apenas internet via cloud FW |

**Suficiência esperada para bloqueio **externo**:** **Alta** — evidência cruzada Fase 2B/2C (publish sem regra → filtrado) vs Fase 2D (**8081 OPEN** com regra).

### Alternativa B — Bind `127.0.0.1:8081`

| Prós | Contras |
| --- | --- |
| Defense-in-depth mesmo com firewall errado | **Recriação** do container Traefik (compose/run inválido sem `-p 127.0.0.1:8081:8081`) |
| Dashboard só local/túnel | Risco operacional **médio** (downtime curto, erro de flags) |
| | Config de produção **fora do Git** (`/opt/traefik/…`) — exige inventário manual no host |

**Recomendação:** **Fase P1** (após A validada), **não** primeira ação.

### Alternativa C — Acesso administrativo privado

| Opção | Papel |
| --- | --- |
| Túnel SSH | Acesso ao dashboard após A (e idealmente B) |
| VPN | Não inventariada no projeto — fora de escopo |
| BasicAuth / IP allowlist no Traefik | Endurecimento **config** — exige editar `/opt/traefik/traefik.yml` + reload |

**Recomendação:** combinar **A** + documentar **túnel SSH** para operadores; **C (auth)** como **P2** se dashboard ainda necessário.

### Decisão técnica

**Executar primeiro Alternativa A** (delete **792228** + sync). **Não** recriar Traefik na P0. Reavaliar **B** se sondas externas ainda **OPEN** após A.

---

## 5. Plano de execução futuro (Alternativa A)

> **Pré-requisitos:** autorização explícita por escrito; janela sem outras mudanças; operador com acesso Hostinger MCP ou hPanel.

### 5.1 Antes (baseline)

1. **`vps_firewall_get`** `firewallId: 229611` — salvar JSON completo (evidência pré).
2. **`vps_virtual-machines_get`** `1462450` — confirmar `firewall_group_id` e `state: running`.
3. **Sondas externas** (origem documentada, timeout **3 s**, **5×**, intervalo **5 s**):
   - TCP **80, 443, 8081, 50051** → registrar OPEN/CLOSED/FILTERED.
   - `GET http://147.79.81.2:8081/dashboard/` e `/api/overview` → status HTTP.
4. **HTTPS smoke** (read-only):
   - `https://api.sstflow.connexto.com.br/health`
   - `https://api.nexosign.com.br/digital-signer/v1/health/live`
   - `https://api-nexo-assist.connexto.com.br/health/live`
5. **FlowDeploy MCP:** `servers_health` id **193d98b5-…** — registrar status agente.

### 5.2 Alteração mínima

| Passo | Operação Hostinger | Parâmetros |
| --- | --- | --- |
| 1 | `vps_firewall_delete-rule` | `firewallId`: **229611**, `ruleId`: **792228** |
| 2 | `vps_firewall_sync-to-all-assigned-v-ms` | `firewallId`: **229611** |

**Não alterar:** regras **792201, 792202, 792227, 792203, 792204**.

**Registro pós-delete:** `vps_firewall_get` até `is_synced: true`.

**Snapshot da regra removida (rollback):**

```text
id: 792228
action: accept
protocol: TCP
port: 8081
source: any
source_detail: any
```

### 5.3 Depois (validação §4)

Repetir itens **5.1** na mesma ordem.

| Critério | Sucesso objetivo |
| --- | --- |
| TCP **8081** externo | **CLOSED** ou **FILTERED** (5 tentativas; **não** classificar só por 1 timeout) |
| HTTP dashboard/API | **Sem** resposta útil publicamente (timeout, reset, ou **≠ 200** com corpo dashboard) |
| TCP **80, 443, 50051** | Permanecem **OPEN** (operacional) |
| HTTPS apps Connexto | **200** nos três health |
| Agente | `servers_health` **ok** / agent **online** |
| Regressão | Nenhum serviço crítico fora dos critérios acima |

**Se TCP 8081 ainda OPEN após delete:** escalar para **Alternativa B** + investigar UFW/host bind (console Hostinger); **não** reabrir 8081 na cloud sem análise.

### 5.4 Rollback

| Passo | Operação | Detalhe |
| --- | --- | --- |
| 1 | `vps_firewall_create-rule` | `firewallId`: 229611, `protocol`: TCP, `port`: `8081`, `source`: any, `source_detail`: any |
| 2 | `vps_firewall_sync-to-all-assigned-v-ms` | `firewallId`: 229611 |
| 3 | Validar | TCP 8081 **OPEN** novamente; confirmar intencionalidade se rollback for definitivo |

**Nota:** novo rule ID pode **≠ 792228** — registrar ID gerado.

---

## 6. Plano contingente — Alternativa B (somente se A falhar)

**Não executar na P0.**

1. No host (console/SSH): capturar `docker inspect traefik` completo e backup de `/opt/traefik/traefik.yml`.
2. Recriar container equivalente alterando publish de `-p 8081:8081` para `-p 127.0.0.1:8081:8081` (preservar **80, 443, 50051** e volumes).
3. Downtime estimado: **segundos a poucos minutos** (restart Traefik).
4. Rollback: restaurar run/compose anterior + start.
5. Validar critérios §4 + acesso admin via `ssh -L 8081:127.0.0.1:8081`.

---

## 7. Riscos e impacto

| Risco | Probabilidade | Impacto | Mitigação |
| --- | --- | --- | --- |
| Operador perde dashboard remoto direto | Alta (esperado) | Baixo | Túnel SSH / console |
| Indisponibilidade **443** | Muito baixa | Alto | Não tocar regras 80/443; não reiniciar Traefik em A |
| Agente **50051** offline | Muito baixa | Alto | Não tocar **792227**; validar `servers_health` |
| 8081 ainda aberto (UFW/bind) | Baixa–média | Médio | Sondas pós-change; escalar B |
| IPv6 bypass | Desconhecida | Médio | Sonda opcional para `[2a02:4780:…]:8081` |
| Sync firewall atrasada | Baixa | Baixo | Aguardar `is_synced: true` antes de validar |

---

## 8. Testes antes e depois (checklist)

```text
[ ] vps_firewall_get 229611 (JSON salvo)
[ ] TCP 80,443,8081,50051 ×5
[ ] GET :8081/dashboard/ e /api/overview
[ ] HTTPS health ×3 apps Connexto
[ ] servers_health agente Outcoders
--- EXECUÇÃO A (autorizada) ---
[ ] delete-rule 792228 + sync
[ ] vps_firewall_get (sem 8081)
[ ] Repetir sondas e health
[ ] Documentar resultados em relatório pós-remediação
```

---

## 9. Dependências e limitações

| Limitação | Impacto no plano |
| --- | --- |
| SSH indisponível desta estação | Plano A não depende de SSH |
| Conteúdo `/opt/traefik/traefik.yml` não lido | Endurecimento `api.dashboard`/auth fica **P2** |
| mTLS **50051** não auditado | Fora do escopo P0; não alterar **50051** |
| UFW/nftables no Ubuntu | Não verificado — gap documentado |
| Commit/push/deploy | **Fora de escopo** P0 |

---

## 10. Próxima etapa

1. Responsável **aprovar** execução da **Alternativa A** (texto explícito).
2. Executar §5 em janela acordada; publicar relatório **pós-change** (sugestão: `reports/connexto-security-baseline-traefik-p0-remediation-executed-2026-11-03.md`).
3. Se validação OK: encerrar P0; opcionalmente agendar **P1 bind local** e **P2** desabilitar dashboard ou BasicAuth.

**Nenhuma alteração foi feita na produção durante a Fase 2E.**
