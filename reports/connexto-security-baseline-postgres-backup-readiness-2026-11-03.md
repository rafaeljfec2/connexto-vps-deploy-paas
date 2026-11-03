# Connexto Security Baseline — PostgreSQL Backup Readiness (Outcoders)

**Data:** 2026-11-03  
**Sessão:** `connexto-postgres-backup-readiness-2026-11-03`  
**VPS:** **147.79.81.2** (Hostinger **1462450**, agent FlowDeploy **193d98b5-2e29-4d70-b8ba-d00568b9c88a**)  
**Projeto ai-memory:** `default/rafaeljfec2-connexto-vps-deploy-paas`  
**Remediação Docker:** **não executada** (sem `--step`, sem stop/rm/run).

---

## 1. Encerramento executivo

| Item | Status |
| --- | --- |
| **Backup de configuração (`--backup-only`)** | **Pendente** — script **não** executado no VPS (sem shell) |
| **`rollback.sh` gerado** | **Pendente** (depende do passo acima) |
| **Backup lógico PostgreSQL (`pg_dump`)** | **Não verificável** / **sem evidência** de dump recente |
| **Backups Hostinger (VM)** | **Existentes** (2 pontos API) — **restauração não testada** |
| **Inventário parcial (MCP read-only)** | **Registrado** abaixo |
| **Preparação para `--step postgres`** | **Interrompida** — ver §8 |

**PostgreSQL operacional:** agent health **ok**; container `postgres` **running** (MCP listagem).

**Confirmação:** nenhuma remediação de container, firewall ou rede foi executada nesta sessão.

---

## 2. Bloqueio principal — execução no VPS

### 2.1 Tentativa SSH (esta estação)

```text
ssh -o BatchMode=yes paasdeploy@147.79.81.2
→ Permission denied (publickey,password)
```

Comando autorizado **não** executado:

```bash
bash scripts/outcoders-perimeter-hardening.sh --backup-only
```

### 2.2 MCP Hostinger

- Sem terminal / execução OS (sessões anteriores).
- `vps_docker_*`: OS sem Docker Manager.

### 2.3 FlowDeploy MCP

- `servers_manage`: ações fixas (`agent_logs`, …) — **sem** shell genérico.
- `containers_get` remoto: **404** (limitação conhecida) — **sem** `docker inspect` completo via API.

**Desbloqueio necessário:** console **hPanel** no Outcoders **ou** chave SSH para `paasdeploy@147.79.81.2` (executar `--backup-only` manualmente ou delegar ao agente).

---

## 3. Inventário PostgreSQL (FlowDeploy MCP — read-only)

**Fonte:** `containers_list` + `volumes_list`, **2026-11-03 ~16:40 UTC**.  
**Limitação:** sem `HostIp` na API; sem env/entrypoint/cmd (não expostos).

| Campo | Valor |
| --- | --- |
| Nome | `postgres` |
| ID (curto) | `367445a47a3a` |
| Imagem | `pgvector/pgvector:pg17` |
| Estado | `running` |
| Status textual | `Up 18 minutes` *(reinício recente — não causado por esta sessão)* |
| Health (MCP) | *(vazio no list)* |
| FlowDeploy managed | `false` |
| Redes | `bridge`, `paasdeploy` |
| Publish host | `5432` → `5432` (TCP, duplicado na listagem MCP) |
| Volume | `pgdata-axiom` → `/var/lib/postgresql/data` |
| Mountpoint host | `/var/lib/docker/volumes/pgdata-axiom/_data` |

**Variáveis de ambiente / Entrypoint / Cmd:** **pendente** — requer `docker inspect` no host.

**PortBindings / HostIp:** **pendente** — requer `docker inspect` ou `ss` no host.

---

## 4. Infraestrutura host (MCP read-only)

### 4.1 `servers_stats` (Outcoders)

| Métrica | Valor |
| --- | --- |
| Disco total | ~206,9 GB |
| Disco usado | ~47,1 GB |
| Disco disponível | **~159,8 GB** |
| Memória total | ~16,8 GB |
| CPU cores | 4 |
| OS | Ubuntu 24.04.5 LTS |

**Conclusão:** espaço **suficiente** para novo backup lógico **quando autorizado** (ordem de grandeza GB livres).

### 4.2 Agente FlowDeploy

`servers_health` → **ok**, latência ~4 ms.

### 4.3 Firewall Hostinger (229611)

6 regras accept (22, 80, 443, 8081, 50051, 50052). **Sem** accept 5432 (pós-remoção regra 857627).

### 4.4 Sonda externa TCP 5432

| UTC | Origem | Resultado |
| --- | --- | --- |
| 2026-11-03T16:41:25Z | WSL auditor | **CLOSED_OR_FILTERED** |

*(Diverge de sondas anteriores OPEN — possível combinação firewall + bind; não substitui inspect no host.)*

---

## 5. Backups reais dos dados PostgreSQL

### 5.1 Volume `pgdata-axiom`

- **Existe** (MCP `volumes_list`).
- **Integridade / tamanho do dataset:** **não verificado** (sem acesso ao filesystem).

### 5.2 Backups lógicos (`pg_dump`, cron, arquivos `.sql`/`.dump`)

- **Não verificável** sem shell.
- **Nenhuma** evidência coletada nesta sessão.

### 5.3 Backups Hostinger (`vps_backups_list`, VM 1462450)

| Backup ID | Criado (UTC) | Tamanho (bytes) | restore_time (s) |
| --- | --- | --- | --- |
| 57754619 | 2026-10-30T12:16:08Z | 25 754 624 | 4812 |
| 56908918 | 2026-10-23T09:11:18Z | 18 455 552 | 4812 |

**Observações:**

- Pontos **existem** na API Hostinger.
- Tamanhos **pequenos** em relação ao disco usado (~47 GB) — **não** comprova backup consistente só do PostgreSQL nem substitui `pg_dump`.
- **Restauração testada:** **não** — sem evidência.
- **Não** foi executado restore/snapshot (fora de escopo).

### 5.4 Snapshot Hostinger (`vps_snapshots_get`)

Metadados presentes (`created_at` 2026-11-03T16:41:08Z); **não** usado como backup de dados validado.

---

## 6. Artefatos do script (pendentes)

Esperados após `--backup-only` no VPS (referência `scripts/outcoders-perimeter-hardening.sh`):

| Artefato | Caminho esperado no VPS |
| --- | --- |
| Backup dir | `~/security-hardening-backups/backup-YYYYMMDD-HHMMSS/` |
| Link latest | `~/security-hardening-backups/latest` |
| Inspect JSON | `inspect-postgres.json`, `inspect-*-pre.json` |
| Rollback | `rollback.sh` |
| Host diag | `docker-ps.txt`, `ss-lntup.txt`, `ufw.txt`, `iptables-S.txt`, `nft-ruleset.txt` |

**Estado:** **nenhum** artefato gerado nesta sessão.

---

## 7. Estado do container antes / depois

| Momento | Container `postgres` |
| --- | --- |
| Antes (MCP) | `running`, `Up 18 minutes` |
| Depois (MCP) | **Inalterado** — mesma listagem, sem ações de write |

---

## 8. Decisão — interrupção da preparação

Conforme autorização §2:

> Se não existir backup válido dos **dados**, interrompa a preparação e solicite autorização específica para gerar um novo backup.

**Avaliação:**

- Backup de **configuração** + `rollback.sh`: **não** produzidos (bloqueio shell).
- Backup **lógico** PostgreSQL: **sem evidência**.
- Backups **Hostinger VM**: existem, porém **não** validados para restore de PG nem substituem `pg_dump` sem teste.

**Ação:** preparação **interrompida**. **Não** executar `--step postgres` até:

1. **Acesso shell** + `bash scripts/outcoders-perimeter-hardening.sh --backup-only` e revisão de `rollback.sh`.
2. **Autorização explícita** para **`pg_dump`** (ou outro backup lógico) **e** evidência de sucesso (tamanho, timestamp, caminho).
3. *(Recomendado)* evidência de restore testado ou aceite documentado de risco.

---

## 9. Riscos e pendências

| Risco | Severidade |
| --- | --- |
| Remediação sem `rollback.sh` testado | Alta |
| Remediação sem backup lógico PG | Alta |
| Container PG reiniciado recentemente (`Up 18 minutes`) | Média — confirmar causa no host |
| Exposição 5432: sonda externa fechada, publish Docker ainda declarado MCP | Média — confirmar bind no inspect |

---

## 10. Próxima ação recomendada

1. Operador: console Hostinger **ou** SSH → executar `--backup-only`, anexar caminhos e hash/tamanho de `rollback.sh` (sem secrets).
2. Solicitar ao responsável **autorização para `pg_dump`** (formato custom/plain, destino, retenção).
3. Só então autorizar **`--step postgres`** (remediação publish).

---

## 11. Comandos / chamadas desta sessão

| Ação | Resultado |
| --- | --- |
| `ssh paasdeploy@147.79.81.2` | Falha publickey |
| FlowDeploy `containers_list` (Outcoders) | Inventário postgres/redis/… |
| FlowDeploy `volumes_list` | `pgdata-axiom` presente |
| FlowDeploy `servers_stats` | Disco ~160 GB livre |
| FlowDeploy `servers_health` | ok |
| Hostinger `vps_backups_list` | 2 backups |
| Hostinger `vps_snapshots_get` | metadados |
| Hostinger `vps_firewall_get` | sem 5432 |
| Sonda `/dev/tcp` 5432 | CLOSED_OR_FILTERED |

---

**Fim — aguardando shell no VPS + autorização para backup lógico antes de remediação PostgreSQL.**
