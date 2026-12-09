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
REDIS_IMAGE="${REDIS_IMAGE:-redis:7-alpine}"
APP_BIN="${APP_BIN:-build/bron-apitest}"
HERE="test/api"

CONTAINER_ID=""
REDIS_CONTAINER_ID=""
APP_PID=""
TMP_DIR=""

log() { printf '%s\n' "$*" >&2; }

cleanup() {
	local rc=$?
	if [[ -n "$APP_PID" ]] && kill -0 "$APP_PID" 2>/dev/null; then
		kill "$APP_PID" 2>/dev/null || true
		wait "$APP_PID" 2>/dev/null || true
	fi
	if [[ -n "$CONTAINER_ID" ]]; then
		docker rm -f "$CONTAINER_ID" >/dev/null 2>&1 || true
	fi
	if [[ -n "$REDIS_CONTAINER_ID" ]]; then
		docker rm -f "$REDIS_CONTAINER_ID" >/dev/null 2>&1 || true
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

if [[ -n "${REDIS_ADDR:-}" ]]; then
	log "using external redis at ${REDIS_ADDR}"
else
	command -v docker >/dev/null 2>&1 || {
		log "docker not found and REDIS_ADDR not set."
		exit 1
	}
	REDIS_CONTAINER_ID=$(docker run -d --rm \
		-p 127.0.0.1::6379 \
		"$REDIS_IMAGE")
	REDIS_PORT=$(docker port "$REDIS_CONTAINER_ID" 6379/tcp | head -1 | sed 's/.*://')
	REDIS_ADDR="127.0.0.1:${REDIS_PORT}"
	log "started ${REDIS_IMAGE} on port ${REDIS_PORT}"

	deadline=$((SECONDS + 30))
	while ((SECONDS < deadline)); do
		if docker exec "$REDIS_CONTAINER_ID" redis-cli ping >/dev/null 2>&1; then
			break
		fi
		sleep 0.3
	done
fi

export REDIS_ADDR

# --- application -------------------------------------------------------------

# Test-only secrets. The suite must not depend on, or reuse, the developer's .env.
export ACCESS_SECRET="test-access-secret-0123456789abcdef"
export REFRESH_SECRET="test-refresh-secret-0123456789abcdef"
export ADMIN_LOGIN="superadmin"
export ADMIN_PASSWORD="superadminpassword"
export LINK_SECRET="test-link-secret-0123456789abcdef"

TMP_DIR=$(mktemp -d)
APP_PORT=$(pick_port)
APP_CONFIG="${TMP_DIR}/config.toml"

cat >"$APP_CONFIG" <<EOF
addr = "127.0.0.1:${APP_PORT}"

access_env_key = "ACCESS_SECRET"
refresh_env_key = "REFRESH_SECRET"

admin_env_login = "ADMIN_LOGIN"
admin_env_password = "ADMIN_PASSWORD"
link_secret_env = "LINK_SECRET"

log_level = "error"
log_format = "text"

# The suite issues far more requests per minute than a real client would.
rate_limit = 1000000

access_ttl = "15m"
refresh_ttl = "360h"
EOF

mkdir -p "$(dirname "$APP_BIN")"
go build -o "$APP_BIN" ./cmd/app

export BRON_CONFIG="$APP_CONFIG"

"$APP_BIN" >"${TMP_DIR}/app.log" 2>&1 &
APP_PID=$!

BASE_URL="http://127.0.0.1:${APP_PORT}"
USERS_URL="${BASE_URL}/api/v1/users"
STAFF_URL="${BASE_URL}/api/v1/staff"
HOTELS_URL="${BASE_URL}/api/v1/hotels"
BOOKINGS_URL="${BASE_URL}/api/v1/bookings"
if ! wait_for_http "${BASE_URL}/healthz"; then
	log "--- application log ---"
	cat "${TMP_DIR}/app.log" >&2 || true
	exit 1
fi

run_sql() {
	if [[ -n "$CONTAINER_ID" ]]; then
		docker exec -i "$CONTAINER_ID" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null
	else
		PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" -U "$POSTGRES_USER" -d "$POSTGRES_DB" >/dev/null
	fi
}

# --- run ---------------------------------------------------------------------

# --test turns on parallel execution by default; --jobs 1 forces the files to
# run in order so a failure is attributable and the output stays readable.
# --continue-on-error reports every broken assertion in one pass instead of
# stopping at the first, which matters when each run costs a round trip.
set +e
hurl --test --jobs 1 --continue-on-error --fail-with-body \
	--variable "BASE_URL=${BASE_URL}" \
	--variable "USERS_URL=${USERS_URL}" \
	"$HERE"/*.hurl
status=$?
if ((status == 0)); then
	hurl --test --jobs 1 --continue-on-error --fail-with-body \
		--variable "USERS_URL=${USERS_URL}" \
		--variable "STAFF_URL=${STAFF_URL}" \
		--variable "HOTELS_URL=${HOTELS_URL}" \
		--variable "ADMIN_LOGIN=${ADMIN_LOGIN}" \
		--variable "ADMIN_PASSWORD=${ADMIN_PASSWORD}" \
		"$HERE"/staff/*.hurl
	status=$?
fi
if ((status == 0)); then
	run_sql <<'SQL'
WITH upd AS (
	UPDATE accounts a SET balance = a.balance + 10000
	FROM users u
	WHERE a.user_id = u.id AND u.email = 'staffread@example.com'
	RETURNING a.id
)
INSERT INTO top_ups (account_id, amount) SELECT id, 10000 FROM upd;
SQL
	status=$?
fi
if ((status == 0)); then
	eval "$(python3 -c '
import datetime
today = datetime.datetime.now(datetime.timezone.utc).date()
for name, d in [
    ("CHECKIN_PAST", -1),
    ("CHECKIN_TODAY", 0),
    ("CHECKOUT_TODAY_PLUS2", 2),
    ("CHECKIN_FUTURE", 10),
    ("CHECKOUT_FUTURE", 12),
    ("CHECKIN_OVERLAP", 11),
    ("CHECKOUT_OVERLAP", 13),
    ("CHECKOUT_BACKTOBACK", 14),
]:
    print(f"{name}={(today + datetime.timedelta(days=d)).isoformat()}")
')"
	hurl --test --jobs 1 --continue-on-error --fail-with-body \
		--variable "USERS_URL=${USERS_URL}" \
		--variable "STAFF_URL=${STAFF_URL}" \
		--variable "HOTELS_URL=${HOTELS_URL}" \
		--variable "BOOKINGS_URL=${BOOKINGS_URL}" \
		--variable "ADMIN_LOGIN=${ADMIN_LOGIN}" \
		--variable "ADMIN_PASSWORD=${ADMIN_PASSWORD}" \
		--variable "CHECKIN_PAST=${CHECKIN_PAST}" \
		--variable "CHECKIN_TODAY=${CHECKIN_TODAY}" \
		--variable "CHECKOUT_TODAY_PLUS2=${CHECKOUT_TODAY_PLUS2}" \
		--variable "CHECKIN_FUTURE=${CHECKIN_FUTURE}" \
		--variable "CHECKOUT_FUTURE=${CHECKOUT_FUTURE}" \
		--variable "CHECKIN_OVERLAP=${CHECKIN_OVERLAP}" \
		--variable "CHECKOUT_OVERLAP=${CHECKOUT_OVERLAP}" \
		--variable "CHECKOUT_BACKTOBACK=${CHECKOUT_BACKTOBACK}" \
		"$HERE"/bookings/*.hurl
	status=$?
fi
set -e

if ((status != 0)); then
	log "--- application log (errors only) ---"
	grep -iE 'level=(error|warn)' "${TMP_DIR}/app.log" >&2 || log "(no error lines)"
fi

exit $status
