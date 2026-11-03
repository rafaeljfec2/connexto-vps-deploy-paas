# Connexto Security Baseline — Outcoders Script Validation

**Data:** 2026-11-03  
**Sessão:** Fase 2A.2 — SSH Access Recovery and Read-only Validation / script Outcoders  
**Servidor:** Outcoders `147.79.81.2` (Hostinger VPS ID **1462450**, hostname `srv1462450.hstgr.cloud`)  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Escopo desta etapa:** revisão do script, inventário MCP Hostinger, evidências read-only complementares. **Remediação não executada.**

---

## 1. Resumo executivo

| Entregável | Status |
| --- | --- |
| Inventário MCP Hostinger (VPS) | **Concluído** (read-only) |
| Shell remoto via MCP Hostinger | **Indisponível** |
| Diagnóstico read-only complementar | **Parcial** (API firewall + sondas externas; sem `docker inspect`/`ss` no host) |
| Script `scripts/outcoders-perimeter-hardening.sh` | **Revisado** (backup, rollback, passos incrementais, validações) |
| Testes locais do script | **`bash -n` + `--help` OK** (sem Docker no VPS nesta estação) |
| Execução postgres/redis/minio | **Não realizada** (aguardando autorização) |

**Achado crítico:** o firewall Hostinger **production** (ID 229611) inclui regra **accept TCP 5432 / any**. Mesmo removendo publish Docker, a porta pode permanecer exposta até **remover ou restringir** essa regra (ação separada, não automatizada pelo script).

---

## 2. MCP Hostinger — ferramentas e limitações

### 2.1 Superfície do plugin

Namespace: `plugin-hostinger-cursor-plugin-hostinger-vps`

| Ferramenta MCP | Função |
| --- | --- |
| `search` | Descoberta de operações OpenAPI |
| `execute` | Uma operação |
| `multi-execute` | Até 20 operações encadeadas |

### 2.2 Operações read-only utilizadas nesta sessão

| Operação | Resultado |
| --- | --- |
| `vps_virtual-machines_list` | VPS **1462450**, IPv4 **147.79.81.2**, Ubuntu 24.04, `running` |
| `vps_firewall_list` | Firewall **production** — regras 22, 80, 443, 8081, 50051, 50052, **5432** |
| `vps_snapshots_get` | Snapshot metadata presente (sem restore) |
| `vps_docker_list` | **HTTP 400** — *"OS does not support Docker Manager"* |

### 2.3 Capacidades relevantes (inventário por `search`)

| Categoria | Operações | Read-only? | Shell OS? |
| --- | --- | --- | --- |
| Inventário VPS | `vps_virtual-machines_list`, `_get`, `_metrics` | Sim | Não |
| Ciclo de vida | `_start`, `_stop`, `_restart`, `_recreate` | Não | Não |
| Firewall | `_list`, `_create-rule`, `_activate`, `_sync`, … | Parcial | Não (painel API) |
| Snapshots / backups | `_get`, `_create`, `_restore`, `vps_backups_*` | Parcial | Não |
| SSH keys (root) | `vps_ssh-keys_*` | Parcial | Não (só chaves root) |
| Docker Manager | `vps_docker_*` | Parcial | **Indisponível neste VPS** |
| Console / terminal / exec arbitrário | **Não existe** na API exposta | — | **Não** |

### 2.4 Conclusão sobre acesso shell

O MCP Hostinger **não** oferece terminal, VNC ou execução de comando no SO. `vps_docker_*` seria o caminho mais próximo de inspeção de containers, mas **falhou** neste VPS. Alternativa operacional: **console web hPanel** ou SSH `paasdeploy@147.79.81.2` (bloqueado nesta estação: `Permission denied (publickey)`).

---

## 3. Evidências read-only complementares

### 3.1 Firewall Hostinger (API)

| Porta | Ação | Observação |
| --- | --- | --- |
| 22, 80, 443, 8081, 50051, 50052 | accept | Alinhado a Traefik + agent |
| **5432** | **accept / any** | Explica sonda externa **OPEN** independentemente de bind Docker |
| 6379, 9000 | *(sem regra accept)* | Coerente com sondas **CLOSED_OR_FILTERED** |

### 3.2 Sondas externas (auditor WSL → 147.79.81.2, 2026-11-03)

| Porta | Resultado |
| --- | --- |
| 5432 | **OPEN** |
| 6379 | CLOSED_OR_FILTERED |
| 9000 | CLOSED_OR_FILTERED |
| 443 | OPEN |

### 3.3 Comandos no host (não executados)

Sem shell no VPS, **não** foram coletados:

- `docker inspect` PortBindings / Networks  
- `ss -lntup`, `ufw`, `iptables`, `nft`

O script revisado **captura** esses artefatos em `--backup-only` quando executado no host.

### 3.4 FlowDeploy MCP (contexto anterior)

Inventário remoto: publish 5432/6379/9000; volumes `pgdata-axiom`, `redis-data`; rede `paasdeploy`. `containers_get` remoto **404**. Não repetido nesta sessão.

---

## 4. Correções no script de remediação

Arquivo: `scripts/outcoders-perimeter-hardening.sh`

| Requisito | Implementação |
| --- | --- |
| Backup metadados | `--backup-only`: inspect JSON, `docker ps`, `ss`, `ufw`/`iptables`/`nft` (via sudo se disponível) |
| Rollback executável | `rollback.sh` gerado por container (reconstrói `docker run` **com** `-p` original via Python + inspect salvo) |
| Preservar imagem/volumes/env/rede/entrypoint | Reconstrução a partir de `inspect-*.json`; redes extras via `docker network connect` |
| PostgreSQL pgvector + volume | Sem troca de imagem; `pg_isready` + `SELECT 1` |
| Redis auth | `redis-cli ping` com `REDIS_PASSWORD` **dentro** do container (sem logar secret) |
| MinIO | Preserva entrypoint/cmd; health `/minio/health/live` |
| Passos incrementais | `--step postgres\|redis\|minio\|all` |
| Dry-run | `--dry-run` |
| Fail-closed | Invocação sem flags **recusa** remediate completo (exige `--step` ou modo explícito) |
| Validação isolada | `--validate-only` |
| Rollback manual | `--rollback` (usa `~/security-hardening-backups/latest`) |
| Testes externos | Documenta `nc` externo + variável `EXTERNAL_PROBE_HOST`; **não** confia só em `ss` |
| HTTPS smoke | URLs configuráveis `HTTPS_*` (ajustar no host se domínios diferirem) |
| UFW Hostinger | **Não** altera firewall cloud; comentário explícito sobre regra 5432 |

### 4.1 Testes realizados nesta estação (sem VPS)

```bash
bash -n scripts/outcoders-perimeter-hardening.sh
bash scripts/outcoders-perimeter-hardening.sh --help
```

---

## 5. Plano de execução incremental (após autorização)

Executar **no Outcoders** como `paasdeploy` (console Hostinger ou SSH autorizado):

1. **Pré:** revisar regra firewall 5432 no hPanel; planejar remoção/restrito **após** validar apps (fora do script).
2. `bash scripts/outcoders-perimeter-hardening.sh --backup-only` — revisar `rollback.sh`.
3. `bash scripts/outcoders-perimeter-hardening.sh --step postgres` — validar apps (NexoSign/STT/Assist).
4. Sonda externa: `nc -zv 147.79.81.2 5432` (ainda pode abrir por firewall até regra removida).
5. `--step redis`, depois `--step minio`, repetindo validações.
6. `servers_health` FlowDeploy MCP.
7. Se falha: `bash scripts/outcoders-perimeter-hardening.sh --rollback`.

**Não** usar `containers_stop`/`start` isolado (incidente anterior).

---

## 6. Riscos residuais

| Risco | Mitigação |
| --- | --- |
| Firewall Hostinger aceita 5432 publicamente | Remover/restringir regra 857627 após hardening Docker |
| Recreate container sem inspect completo | `--backup-only` + rollback.sh antes de cada passo |
| URLs HTTPS smoke incorretas no script | Exportar `HTTPS_NEXOSIGN`, `HTTPS_STT`, `HTTPS_NEXO_ASSIST` no host |
| SSH indisponível para operador | Console hPanel |
| MinIO volume nome longo | Resolvido via inspect (não hardcoded) |

---

## 7. Pendências

1. Autorização explícita para **executar** remediação no VPS.  
2. Executar bloco de diagnóstico read-only no host (§4 do briefing) e anexar saídas ao relatório.  
3. Decisão sobre regra firewall **5432** (Hostinger API ou hPanel).  
4. Confirmar domínios HTTPS reais para smoke tests.

---

**Fim — aguardando autorização para remediação no host.**
