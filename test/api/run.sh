#!/usr/bin/env bash
#
# Runs the hurl HTTP contract suite against a real server.
#
# Database selection:
#   * default          - an ephemeral postgres:18 container on a random port
#   * TEST_API_DB=external - use POSTGRES_HOST/PORT/DB/USER/PASSWORD as given,
#     for machines where the docker daemon is unreachable. The database must be
#     throwaway: the suite writes to it and never cleans up.
#
# Everything is torn down on exit, including on failure.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

POSTGRES_IMAGE="${POSTGRES_IMAGE:-postgres:18-alpine}"
APP_BIN="${APP_BIN:-build/bron-apitest}"
STAFF_BIN="${STAFF_BIN:-build/bron-staff-apitest}"
HERE="test/api"

CONTAINER_ID=""
APP_PID=""
STAFF_PID=""
TMP_DIR=""

log() { printf '%s\n' "$*" >&2; }

cleanup() {
	local rc=$?
	if [[ -n "$APP_PID" ]] && kill -0 "$APP_PID" 2>/dev/null; then
		kill "$APP_PID" 2>/dev/null || true
		wait "$APP_PID" 2>/dev/null || true
	fi
	if [[ -n "$STAFF_PID" ]] && kill -0 "$STAFF_PID" 2>/dev/null; then
		kill "$STAFF_PID" 2>/dev/null || true
		wait "$STAFF_PID" 2>/dev/null || true
	fi
	if [[ -n "$CONTAINER_ID" ]]; then
		docker rm -f "$CONTAINER_ID" >/dev/null 2>&1 || true
	fi
	if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
		rm -rf "$TMP_DIR"
	fi
	exit $rc
}
trap cleanup EXIT INT TERM

command -v hurl >/dev/null 2>&1 || {
	log "hurl not found. Install it from https://hurl.dev, then re-run."
	exit 1
}

pick_port() {
	python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

wait_for_http() {
	local url="$1" deadline=$((SECONDS + 60))
	while ((SECONDS < deadline)); do
		if curl -fsS -o /dev/null "$url" 2>/dev/null; then
			return 0
		fi
		sleep 0.3
	done
	log "server did not become ready at $url"
	return 1
}

wait_for_postgres() {
	local deadline=$((SECONDS + 90))
	while ((SECONDS < deadline)); do
		if docker exec "$CONTAINER_ID" pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null 2>&1; then
			return 0
		fi
		sleep 0.5
	done
	log "postgres container did not become ready"
	return 1
}

# --- database ----------------------------------------------------------------

if [[ "${TEST_API_DB:-container}" == "external" ]]; then
	POSTGRES_HOST="${POSTGRES_HOST:-127.0.0.1}"
	POSTGRES_PORT="${POSTGRES_PORT:-5432}"
	POSTGRES_DB="${POSTGRES_DB:?TEST_API_DB=external needs POSTGRES_DB}"
	POSTGRES_USER="${POSTGRES_USER:?TEST_API_DB=external needs POSTGRES_USER}"
	POSTGRES_PASSWORD="${POSTGRES_PASSWORD:?TEST_API_DB=external needs POSTGRES_PASSWORD}"
	log "using external postgres at ${POSTGRES_HOST}:${POSTGRES_PORT}/${POSTGRES_DB}"
else
	command -v docker >/dev/null 2>&1 || {
		log "docker not found. Fix docker access, or run with TEST_API_DB=external."
		exit 1
	}
	docker info >/dev/null 2>&1 || {
		log "docker daemon unreachable."
		log "Either: sudo usermod -aG docker \$USER  (then log in again)"
		log "Or:     TEST_API_DB=external POSTGRES_DB=<throwaway db> make test-api"
		exit 1
	}

	POSTGRES_USER=bron
	POSTGRES_PASSWORD=bron
	POSTGRES_DB=bron_api_test

	CONTAINER_ID=$(docker run -d --rm \
		-e POSTGRES_USER="$POSTGRES_USER" \
		-e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
		-e POSTGRES_DB="$POSTGRES_DB" \
		-p 127.0.0.1::5432 \
		"$POSTGRES_IMAGE")

	POSTGRES_HOST=127.0.0.1
	POSTGRES_PORT=$(docker port "$CONTAINER_ID" 5432/tcp | head -1 | sed 's/.*://')
	log "started ${POSTGRES_IMAGE} on port ${POSTGRES_PORT}"
	wait_for_postgres
fi

export POSTGRES_HOST POSTGRES_PORT POSTGRES_DB POSTGRES_USER POSTGRES_PASSWORD

# --- application -------------------------------------------------------------

# Test-only secrets. The suite must not depend on, or reuse, the developer's .env.
export ACCESS_SECRET="test-access-secret-0123456789abcdef"
export REFRESH_SECRET="test-refresh-secret-0123456789abcdef"
export ADMIN_LOGIN="superadmin"
export ADMIN_PASSWORD="superadminpassword"

TMP_DIR=$(mktemp -d)
APP_PORT=$(pick_port)
STAFF_PORT=$(pick_port)
APP_CONFIG="${TMP_DIR}/config.toml"
STAFF_CONFIG="${TMP_DIR}/staff_config.toml"

cat >"$APP_CONFIG" <<EOF
addr = "127.0.0.1:${APP_PORT}"

access_env_key = "ACCESS_SECRET"
refresh_env_key = "REFRESH_SECRET"

log_level = "error"
log_format = "text"

# The suite issues far more requests per minute than a real client would.
rate_limit = 1000000

access_ttl = "15m"
refresh_ttl = "360h"
EOF

cat >"$STAFF_CONFIG" <<EOF
addr = "127.0.0.1:${STAFF_PORT}"

access_env_key = "ACCESS_SECRET"
refresh_env_key = "REFRESH_SECRET"

admin_env_login = "ADMIN_LOGIN"
admin_env_password = "ADMIN_PASSWORD"

log_level = "error"
log_format = "text"

rate_limit = 1000000

access_ttl = "15m"
refresh_ttl = "360h"
EOF

mkdir -p "$(dirname "$APP_BIN")"
go build -o "$APP_BIN" ./cmd/users
go build -o "$STAFF_BIN" ./cmd/staff

export BRON_CONFIG="$APP_CONFIG"

"$APP_BIN" >"${TMP_DIR}/app.log" 2>&1 &
APP_PID=$!

BASE_URL="http://127.0.0.1:${APP_PORT}"
if ! wait_for_http "${BASE_URL}/healthz"; then
	log "--- application log ---"
	cat "${TMP_DIR}/app.log" >&2 || true
	exit 1
fi

BRON_CONFIG="$STAFF_CONFIG" "$STAFF_BIN" >"${TMP_DIR}/staff.log" 2>&1 &
STAFF_PID=$!

STAFF_URL="http://127.0.0.1:${STAFF_PORT}"
if ! wait_for_http "${STAFF_URL}/healthz"; then
	log "--- staff application log ---"
	cat "${TMP_DIR}/staff.log" >&2 || true
	exit 1
fi

# --- run ---------------------------------------------------------------------

# --test turns on parallel execution by default; --jobs 1 forces the files to
# run in order so a failure is attributable and the output stays readable.
# --continue-on-error reports every broken assertion in one pass instead of
# stopping at the first, which matters when each run costs a round trip.
set +e
hurl --test --jobs 1 --continue-on-error --fail-with-body \
	--variable "BASE_URL=${BASE_URL}" \
	"$HERE"/*.hurl
status=$?
if ((status == 0)); then
	hurl --test --jobs 1 --continue-on-error --fail-with-body \
		--variable "BASE_URL=${BASE_URL}" \
		--variable "STAFF_URL=${STAFF_URL}" \
		--variable "ADMIN_LOGIN=${ADMIN_LOGIN}" \
		--variable "ADMIN_PASSWORD=${ADMIN_PASSWORD}" \
		"$HERE"/staff/*.hurl
	status=$?
fi
set -e

if ((status != 0)); then
	log "--- application log (errors only) ---"
	grep -iE 'level=(error|warn)' "${TMP_DIR}/app.log" >&2 || log "(no error lines)"
	log "--- staff log (errors only) ---"
	grep -iE 'level=(error|warn)' "${TMP_DIR}/staff.log" >&2 || log "(no error lines)"
fi

exit $status
