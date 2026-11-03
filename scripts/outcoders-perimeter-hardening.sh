#!/usr/bin/env bash
# Outcoders perimeter hardening — run ON THE VPS as user paasdeploy (147.79.81.2).
# Removes host publication for postgres, redis, minio while preserving volumes, env, networks, and entrypoints.
# Does NOT touch Traefik, FlowDeploy agent :50051, or application hostPort mappings.
#
# Usage:
#   ./outcoders-perimeter-hardening.sh --backup-only
#   ./outcoders-perimeter-hardening.sh --step postgres|redis|minio|all
#   ./outcoders-perimeter-hardening.sh --rollback
#   ./outcoders-perimeter-hardening.sh --validate-only
#   ./outcoders-perimeter-hardening.sh --dry-run --step postgres
set -euo pipefail

readonly DATA_CONTAINERS=(postgres redis minio)
readonly PRIMARY_NETWORK="${NETWORK:-paasdeploy}"
readonly APP_PROBE_CONTAINER="${APP_PROBE_CONTAINER:-connexto-digital-signer-api}"
readonly BACKUP_ROOT="${BACKUP_ROOT:-$HOME/security-hardening-backups}"
readonly LATEST_LINK="${BACKUP_ROOT}/latest"

BACKUP_DIR=""
DRY_RUN=0
STEP=""
MODE="remediate"

HTTPS_NEXOSIGN="${HTTPS_NEXOSIGN:-https://sign.outcoders.com.br/digital-signer/v1/health/live}"
HTTPS_STT="${HTTPS_STT:-https://stt.outcoders.com.br/health}"
HTTPS_NEXO_ASSIST="${HTTPS_NEXO_ASSIST:-https://assist.outcoders.com.br/health/live}"

log() { printf '[%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
warn() { log "WARN: $*"; }
die() { log "ERROR: $*"; exit 1; }

usage() {
  cat <<'EOF'
Outcoders data-plane perimeter hardening (postgres, redis, minio).

Options:
  --backup-only       Capture inspect/ss/ufw metadata and generate rollback.sh only.
  --step NAME         Run one step: postgres | redis | minio | all (default: all).
  --rollback          Restore containers from BACKUP_DIR or latest backup (re-applies host ports).
  --validate-only     Run post-change validations without modifying containers.
  --dry-run           Print planned actions; no docker mutations.
  --backup-dir PATH   Use or create a specific backup directory.
  -h, --help          Show this help.

Environment:
  NETWORK                 Docker network (default: paasdeploy).
  APP_PROBE_CONTAINER     Container used for internal nc/curl checks.
  EXTERNAL_PROBE_HOST     If set, run bash /dev/tcp probes from this host (optional).

Rollback:
  Each backup includes rollback.sh — full docker run with original port bindings and networks.
EOF
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --backup-only) MODE="backup"; shift ;;
      --rollback) MODE="rollback"; shift ;;
      --validate-only) MODE="validate"; shift ;;
      --dry-run) DRY_RUN=1; shift ;;
      --step)
        STEP="${2:?--step requires postgres|redis|minio|all}"
        shift 2
        ;;
      --backup-dir)
        BACKUP_DIR="${2:?--backup-dir requires path}"
        shift 2
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *)
        die "Unknown argument: $1"
        ;;
    esac
  done
}

require_docker() {
  command -v docker >/dev/null 2>&1 || die "docker not found"
  command -v python3 >/dev/null 2>&1 || die "python3 required for inspect/rollback generation"
}

init_backup_dir() {
  if [[ -n "$BACKUP_DIR" ]]; then
    mkdir -p "$BACKUP_DIR"
    return
  fi
  mkdir -p "$BACKUP_ROOT"
  BACKUP_DIR="$BACKUP_ROOT/backup-$(date +%Y%m%d-%H%M%S)"
  mkdir -p "$BACKUP_DIR"
  ln -sfn "$BACKUP_DIR" "$LATEST_LINK"
  log "Backup directory: $BACKUP_DIR"
}

resolve_backup_dir_for_rollback() {
  if [[ -n "$BACKUP_DIR" ]]; then
    return
  fi
  if [[ -L "$LATEST_LINK" ]] || [[ -d "$LATEST_LINK" ]]; then
    BACKUP_DIR="$(readlink -f "$LATEST_LINK")"
    log "Using latest backup: $BACKUP_DIR"
    return
  fi
  die "No backup found. Run --backup-only first or pass --backup-dir"
}

run_cmd() {
  if [[ "$DRY_RUN" -eq 1 ]]; then
    log "[dry-run] $*"
    return 0
  fi
  "$@"
}

container_exists() {
  docker inspect "$1" >/dev/null 2>&1
}

save_host_diagnostics() {
  log "Saving host diagnostics"
  docker ps --no-trunc >"$BACKUP_DIR/docker-ps.txt" || true
  for name in "${DATA_CONTAINERS[@]}" traefik "$APP_PROBE_CONTAINER"; do
    if container_exists "$name"; then
      docker inspect "$name" >"$BACKUP_DIR/inspect-${name}.json"
    fi
  done
  ss -lntup >"$BACKUP_DIR/ss-lntup.txt" 2>/dev/null || true
  if command -v sudo >/dev/null 2>&1; then
    sudo ufw status verbose >"$BACKUP_DIR/ufw.txt" 2>/dev/null || true
    sudo iptables -S >"$BACKUP_DIR/iptables-S.txt" 2>/dev/null || true
    sudo nft list ruleset >"$BACKUP_DIR/nft-ruleset.txt" 2>/dev/null || true
  else
    warn "sudo not available — skipped ufw/iptables/nft capture"
  fi
}

generate_rollback_script() {
  local rollback_path="$BACKUP_DIR/rollback.sh"
  log "Generating $rollback_path"
  {
    echo "#!/usr/bin/env bash"
    echo "set -euo pipefail"
    echo "# Auto-generated rollback — restores host port bindings from pre-change inspect."
    echo "# Backup: $BACKUP_DIR"
    for name in "${DATA_CONTAINERS[@]}"; do
      if [[ ! -f "$BACKUP_DIR/inspect-${name}.json" ]]; then
        continue
      fi
      echo "echo 'Rolling back $name...'"
      echo "docker stop $name 2>/dev/null || true"
      echo "docker rm $name 2>/dev/null || true"
      inspect_run_argv_from_file "$name" "$BACKUP_DIR/inspect-${name}.json" 1
    done
  } >"$rollback_path"
  chmod +x "$rollback_path"
}

inspect_run_argv_from_file() {
  local name=$1
  local file=$2
  local include_ports=$3
  python3 - "$name" "$file" "$include_ports" "$PRIMARY_NETWORK" <<'PY'
import json, sys, shlex
name, path, include_ports, primary_network = sys.argv[1], sys.argv[2], sys.argv[3] == "1", sys.argv[4]
with open(path) as f:
    data = json.load(f)
if isinstance(data, list):
    data = data[0]
cfg = data["Config"]
hc = data["HostConfig"]
parts = ["docker", "run", "-d", "--name", name]
restart = hc.get("RestartPolicy", {}).get("Name") or "unless-stopped"
if restart == "no":
    restart = "unless-stopped"
parts += ["--restart", restart]
if cfg.get("User"):
    parts += ["--user", cfg["User"]]
networks = list((data.get("NetworkSettings") or {}).get("Networks") or {})
primary = primary_network if primary_network in networks else (
    "paasdeploy" if "paasdeploy" in networks else (networks[0] if networks else "bridge")
)
parts += ["--network", primary]
if include_ports:
    for container_port, bindings in (hc.get("PortBindings") or {}).items():
        if not bindings:
            continue
        host_port = bindings[0].get("HostPort") or ""
        host_ip = bindings[0].get("HostIp") or "0.0.0.0"
        if host_port:
            parts += ["-p", f"{host_ip}:{host_port}:{container_port.split('/')[0]}"]
mounts = data.get("Mounts") or []
for m in mounts:
    if m.get("Type") == "volume":
        spec = f"{m['Name']}:{m['Destination']}"
    else:
        ro = ":ro" if not m.get("RW", True) else ""
        spec = f"{m['Source']}:{m['Destination']}{ro}"
    parts += ["-v", spec]
for env_line in cfg.get("Env") or []:
    parts += ["-e", env_line]
entrypoint = cfg.get("Entrypoint") or []
if entrypoint:
    if len(entrypoint) == 1:
        parts += ["--entrypoint", entrypoint[0]]
    else:
        parts += ["--entrypoint", entrypoint[0]]
        parts.extend(entrypoint[1:])
cmd = cfg.get("Cmd") or []
parts.append(cfg["Image"])
parts.extend(cmd)
# Emit as shell-safe script line
import shlex
print(" ".join(shlex.quote(p) for p in parts))
extra_networks = [n for n in networks if n != primary]
for net in extra_networks:
    print(f"docker network connect {shlex.quote(net)} {shlex.quote(name)} || true")
PY
}

recreate_without_host_ports() {
  local name=$1
  if ! container_exists "$name"; then
    warn "Container $name not found — skip"
    return 0
  fi
  log "Recreating $name without host port publish"
  docker inspect "$name" >"$BACKUP_DIR/inspect-${name}-pre.json"
  local run_line
  run_line=$(inspect_run_argv_from_file "$name" "$BACKUP_DIR/inspect-${name}-pre.json" 0)
  run_cmd docker stop "$name"
  run_cmd docker rm "$name"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    log "[dry-run] recreate commands for $name:"
    printf '%s\n' "$run_line"
    return 0
  fi
  local run_script="$BACKUP_DIR/run-${name}-nohost.sh"
  {
    echo "#!/usr/bin/env bash"
    echo "set -euo pipefail"
    printf '%s\n' "$run_line"
  } >"$run_script"
  chmod +x "$run_script"
  bash "$run_script"
  if docker port "$name" 2>/dev/null | grep -q .; then
    die "$name still has published ports after recreate"
  fi
  log "$name recreated — docker port is empty"
}

validate_postgres() {
  container_exists postgres || return 0
  log "Validating PostgreSQL"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  docker exec postgres pg_isready -q || die "pg_isready failed"
  local db_user
  db_user=$(docker exec postgres printenv POSTGRES_USER 2>/dev/null || true)
  if [[ -z "$db_user" ]]; then
    db_user=postgres
  fi
  docker exec postgres psql -U "$db_user" -d postgres -c 'SELECT 1' >/dev/null \
    || die "PostgreSQL SELECT 1 failed (wrong credentials or empty init?)"
}

validate_redis() {
  container_exists redis || return 0
  log "Validating Redis (authenticated ping inside container)"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  docker exec redis sh -c '
    if [ -n "${REDIS_PASSWORD:-}" ]; then
      redis-cli -a "$REDIS_PASSWORD" ping 2>/dev/null | grep -q PONG
    else
      redis-cli ping 2>/dev/null | grep -q PONG
    fi
  ' || die "Redis ping failed"
}

validate_minio() {
  container_exists minio || return 0
  log "Validating MinIO health"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  docker exec minio sh -c 'wget -qO- http://127.0.0.1:9000/minio/health/live >/dev/null 2>&1' \
    || docker exec minio sh -c 'curl -sf http://127.0.0.1:9000/minio/health/live >/dev/null' \
    || warn "MinIO health endpoint not reachable from inside container"
}

internal_connectivity() {
  if ! container_exists "$APP_PROBE_CONTAINER"; then
    warn "Probe container $APP_PROBE_CONTAINER missing — skip internal nc"
    return 0
  fi
  log "Internal connectivity via $APP_PROBE_CONTAINER"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  docker exec "$APP_PROBE_CONTAINER" sh -c '
    command -v nc >/dev/null 2>&1 || exit 0
    nc -z postgres 5432 && nc -z redis 6379 && nc -z minio 9000
  ' || warn "nc check failed — verify manually from dependent apps"
}

local_listener_check() {
  log "Local listeners on data ports (ss — not proof of external exposure)"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  if ss -lntup 2>/dev/null | grep -E ':(5432|6379|9000)\b'; then
    warn "Data ports still appear in ss output on host (may be docker-proxy until refresh)"
  else
    log "OK: no ss match for 5432/6379/9000 on host"
  fi
}

external_probe_hint() {
  log "External verification MUST be run from outside the VPS, e.g.:"
  log "  nc -zv 147.79.81.2 5432 6379 9000   # expect failure after hardening + firewall fix"
  log "Hostinger firewall rule TCP/5432 accept-any is a separate remediation (not auto-changed)."
  if [[ -n "${EXTERNAL_PROBE_HOST:-}" ]]; then
    log "Running EXTERNAL_PROBE_HOST probes from $EXTERNAL_PROBE_HOST"
    ssh "$EXTERNAL_PROBE_HOST" 'for p in 5432 6379 9000; do timeout 2 bash -c "echo >/dev/tcp/147.79.81.2/$p" 2>/dev/null && echo "$p:OPEN" || echo "$p:CLOSED"; done' \
      || warn "EXTERNAL_PROBE_HOST probe failed"
  fi
}

https_smoke() {
  log "HTTPS smoke tests (Traefik)"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    return 0
  fi
  local url code
  for url in "$HTTPS_NEXOSIGN" "$HTTPS_STT" "$HTTPS_NEXO_ASSIST"; do
    code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 20 "$url" || echo ERR)
    if [[ "$code" != "200" ]]; then
      warn "$url returned HTTP $code"
    else
      log "$url HTTP 200"
    fi
  done
}

flowdeploy_agent_hint() {
  log "Verify FlowDeploy agent: MCP servers_health on Outcoders agent (expect ok)."
}

run_validations() {
  validate_postgres
  validate_redis
  validate_minio
  internal_connectivity
  local_listener_check
  external_probe_hint
  https_smoke
  flowdeploy_agent_hint
}

run_step() {
  local step=$1
  case "$step" in
    postgres)
      recreate_without_host_ports postgres
      sleep 3
      validate_postgres
      internal_connectivity
      https_smoke
      ;;
    redis)
      recreate_without_host_ports redis
      sleep 2
      validate_redis
      internal_connectivity
      ;;
    minio)
      recreate_without_host_ports minio
      sleep 2
      validate_minio
      internal_connectivity
      ;;
    *)
      die "Unknown step: $step"
      ;;
  esac
}

execute_rollback() {
  resolve_backup_dir_for_rollback
  [[ -x "$BACKUP_DIR/rollback.sh" ]] || die "Missing $BACKUP_DIR/rollback.sh"
  log "Executing rollback from $BACKUP_DIR"
  if [[ "$DRY_RUN" -eq 1 ]]; then
    log "[dry-run] bash $BACKUP_DIR/rollback.sh"
    return 0
  fi
  bash "$BACKUP_DIR/rollback.sh"
  run_validations
}

main() {
  parse_args "$@"
  require_docker
  if [[ "$MODE" == "remediate" ]] && [[ -z "$STEP" ]]; then
    die "Refusing default full remediate. Pass --step postgres|redis|minio|all or --backup-only|--rollback|--validate-only"
  fi
  if [[ "$MODE" != "validate" ]]; then
    init_backup_dir
  fi

  case "$MODE" in
    backup)
      save_host_diagnostics
      generate_rollback_script
      log "Backup complete. Review rollback.sh before any --step."
      ;;
    rollback)
      execute_rollback
      ;;
    validate)
      run_validations
      ;;
    remediate)
      save_host_diagnostics
      generate_rollback_script
      case "$STEP" in
        all)
          run_step postgres
          run_step redis
          run_step minio
          run_validations
          ;;
        postgres | redis | minio)
          run_step "$STEP"
          log "Stopped after --step $STEP. Run validations and external probes before next step."
          run_validations
          ;;
        *)
          die "Invalid --step: $STEP (use postgres|redis|minio|all)"
          ;;
      esac
      ;;
  esac
  log "Finished (mode=$MODE step=$STEP dry_run=$DRY_RUN)."
}

main "$@"
