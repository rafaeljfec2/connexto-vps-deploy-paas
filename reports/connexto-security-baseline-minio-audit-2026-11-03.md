# Connexto Security Baseline — MinIO Audit (Outcoders, Fase 2C)

**Data:** 2026-11-03  
**Sessão:** `connexto-security-baseline-minio-audit-2026-11-03`  
**VPS:** **147.79.81.2** (Hostinger **1462450**, FlowDeploy **193d98b5-2e29-4d70-b8ba-d00568b9c88a**)  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Modo:** auditoria **read-only** — produção inalterada.

---

## 1. Entrega (§8)

| # | Item | Resultado |
| --- | --- | --- |
| 1 | **Estado MinIO** | `running`, `Up 3 days`, `minio/minio:latest` (release label 2025-09-07) |
| 2 | **Firewall Hostinger 9000/9001** | **Nenhuma** regra accept para 9000 ou 9001 |
| 3 | **PortBindings / HostIp** | Publish **9000:9000** (MCP); **9001 não publicado** no inventário MCP; HostIp **não verificável** |
| 4 | **Sondas externas** | 9000 e 9001: **5× FILTERED_OR_TIMEOUT** cada (timeout 3 s) |
| 5 | **Apps dependentes** | NexoSign + STT Flow → `http://minio:9000`; Nexo Assist sem MinIO |
| 6 | **Endpoint interno** | **`minio:9000`** na rede `paasdeploy` (HTTP path-style S3) |
| 7 | **Riscos** | Publish host 9000; credenciais S3 nas apps (secrets); auth MinIO root/console **não auditado** |
| 8 | **Não verificável** | Entrypoint/Cmd, env container, console :9001 interno, `docker inspect`, UFW/ss |
| 9 | **Próxima etapa** | Aguardar autorização para `--step minio` (script hardening) ou encerrar baseline se risco público aceito |

**Remediação:** **não executada**.

---

## 2. Firewall Hostinger

**Ferramentas:** `vps_firewall_get` (229611), `vps_virtual-machines_get` (1462450) — **~16:50 UTC**.

| Verificação | Resultado |
| --- | --- |
| VPS → firewall | `firewall_group_id` **229611** |
| `is_synced` | **true** |
| Regra TCP **9000** | **Ausente** |
| Regra TCP **9001** | **Ausente** |
| Accept atuais | 22, 80, 443, 8081, 50051, 50052 |

---

## 3. Docker / MinIO (FlowDeploy MCP)

**Ferramenta:** `containers_list`.

| Campo | Valor |
| --- | --- |
| Container | `minio` (`11ecc5a69481`) |
| Imagem | `minio/minio:latest` (label version RELEASE.2025-09-07T16-13-09Z) |
| Estado | `running` — `Up 3 days` |
| Redes | **`bridge`**, **`paasdeploy`** |
| Publish MCP | **9000 → 9000** (TCP, entrada duplicada na listagem) |
| **9001 console** | **Não aparece** em `ports` — **não publicado no host** via MCP |
| Volume Docker | `3b3ef3284171b462c69118ac8514f14bd09e30f2b6f9c2671fe7ad1a258440cf` |
| Mount | `/data` ← `/var/lib/docker/volumes/…/_data` |
| Entrypoint / Cmd / env / health | **Não verificável** (sem inspect remoto) |
| HostIp | **Não verificável** |

---

## 4. Dependências (FlowDeploy `env_list`)

Valores de **access key / secret key omitidos** neste relatório.

| App | Endpoint | Bucket (não secret) | Rede |
| --- | --- | --- | --- |
| **connexto-digital-signer-api** | `S3_ENDPOINT=http://minio:9000` | `connexto-signer` | `paasdeploy` |
| **connexto-stt-flow** | `STORAGE_ENDPOINT=http://minio:9000` | `sstflow-docs` | `paasdeploy` |
| **connexto-nexo-assist-api** | — | — | sem MinIO no env |

**Credenciais:** `S3_ACCESS_KEY_ID` (secret), `S3_SECRET_ACCESS_KEY` (presente no FlowDeploy — **recomenda-se marcar como secret** no painel); STT `STORAGE_ACCESS_KEY` / `STORAGE_SECRET_KEY` (secrets).

**IP público / host:** nenhum endpoint de app aponta para `147.79.81.2:9000`.

---

## 5. Sondas externas

**Origem:** `RAFAEL` (WSL) · **Timeout:** 3 s · **Intervalo:** 5 s

### Porta 9000 (API S3)

| UTC | Tentativa | Resultado |
| --- | --- | --- |
| 2026-11-03T16:50:05Z | 1 | FILTERED_OR_TIMEOUT |
| 16:50:13Z | 2 | FILTERED_OR_TIMEOUT |
| 16:50:21Z | 3 | FILTERED_OR_TIMEOUT |
| 16:50:29Z | 4 | FILTERED_OR_TIMEOUT |
| 16:50:37Z | 5 | FILTERED_OR_TIMEOUT |

### Porta 9001 (console — testada sem publish MCP confirmado)

| UTC | Tentativa | Resultado |
| --- | --- | --- |
| 2026-11-03T16:50:40Z | 1 | FILTERED_OR_TIMEOUT |
| 16:50:48Z | 2 | FILTERED_OR_TIMEOUT |
| 16:50:56Z | 3 | FILTERED_OR_TIMEOUT |
| 16:51:04Z | 4 | FILTERED_OR_TIMEOUT |
| 16:51:12Z | 5 | FILTERED_OR_TIMEOUT |

**Classificação:** **exposição pública não observada** (nenhuma OPEN). Sem tentativa de auth S3 ou listagem de buckets.

---

## 6. Análise comparativa (PG / Redis / MinIO)

| Serviço | Regra Hostinger accept | Publish Docker host | Sonda externa (esta sessão / recente) |
| --- | --- | --- | --- |
| **PostgreSQL 5432** | **Removida** (ex-857627) | 5432:5432 | Fechada/filtrada após firewall |
| **Redis 6379** | Nunca houve | 6379:6379 | FILTERED_OR_TIMEOUT (Fase 2B) |
| **MinIO 9000** | Nunca houve | 9000:9000 | FILTERED_OR_TIMEOUT (Fase 2C) |
| **MinIO 9001** | Nunca houve | **Não no MCP** | FILTERED_OR_TIMEOUT |

MinIO alinha-se a **Redis** na borda (default deny cloud + sonda não OPEN), com **publish Docker** ainda presente na API.

---

## 7. Riscos residuais

| Risco | Severidade / nota |
| --- | --- |
| Publish **9000:9000** no host | Média — abertura futura no firewall expõe S3 |
| Console **9001** | Baixa na borda (não publicado MCP); **interno** não auditado |
| Credenciais S3 | Apps usam keys; rotação/governance fora do escopo desta auditoria |
| `MINIO_ROOT_*` no container | **Não verificável** sem inspect |
| Objetos sensíveis em buckets | Não inventariado (read-only, sem API S3 externa) |

---

## 8. Limitações MCP

- `containers_get` remoto: **404**
- Sem SSH / console OS nesta estação
- Hostinger: sem execução remota
- Nenhum teste de health HTTP MinIO executado (opcional e não necessário para escopo)

**Ferramentas:** Hostinger `vps_firewall_get`, `vps_virtual-machines_get`; FlowDeploy `containers_list`, `env_list` (NexoSign, STT); sondas bash `/dev/tcp`.

---

## 9. Recomendação (não autorizada)

Quando houver autorização e backup adequado:

- `scripts/outcoders-perimeter-hardening.sh --backup-only` + `--step minio` (preservar volume hash, entrypoint/cmd, env).
- **Não** publicar 9001 no host; manter console apenas interno se necessário.
- Revisar classificação **secret** das chaves S3 no FlowDeploy.

**Impacto:** NexoSign e STT Flow dependem de `minio:9000` — validar uploads após hardening.

---

## 10. Confirmação de escopo

Nenhuma alteração em containers, firewall, credenciais MinIO, commit ou script de remediação.

---

## 11. Artefatos

- Relatório: `reports/connexto-security-baseline-minio-audit-2026-11-03.md`
- Sessão: `sessions/connexto-security-baseline-minio-audit-2026-11-03.md`

---

**Fim — Fase 2C read-only. Aguardando autorização para remediação Docker MinIO, se desejada.**
