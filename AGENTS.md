# AGENTS.md — testing changes in bron

## Scope: build only what was named

Do exactly the requested change. If the request is a migration, the deliverable is
the migration file. If it is a service, that service — nothing else.

- Do not add a handler, a route, a command, a helper, or a test layer that the
  request did not name.
- If the change needs a new type, or an existing type or interface edited, **ask**
  before touching it. Do not decide silently.
- A tree that does not compile because the request was deliberately narrow is the
  expected result of a narrow request, not a problem to fix on your own.

## No comments

Write no comments. Not in Go, not in SQL migrations, not in Makefile, shell scripts,
config, or tests. No doc blocks above functions, no trailing "why" notes, no section
dividers, no TODOs. If a name does not carry the meaning, the fix is a better name or a
smaller function; if it still needs explaining, say it in the reply, not in the file.

The only exception is what a tool needs to parse the file at all: goose requires
`-- +goose Up`, `-- +goose Down`, `-- +goose StatementBegin`, `-- +goose StatementEnd`.
Those are syntax.

When editing a file that already has comments, add none of your own; when asked to clean
or rewrite a file, drop its comments as part of that work. Prose belongs in `AGENTS.md`,
`QWEN.md` and review documents, never in source.

## Order of work

1. Read the files you need.
2. Write every file in scope.
3. **Run nothing in between.** No `go build`, no `go vet`, no linter, no server
   started for a smoke check, no `git status` used as a verification step.
4. If the request explains logic, write its tests first, then the implementation.
5. Only after the implementation is finished, run the tests — once.

Never create temporary Go programs to poke at the database, and never create throwaway
databases. `brondb` is the local development database: use it. Ad hoc probe files under
`.qwen/tmp/` and `CREATE DATABASE` runs are forbidden — they cost the round trip and
leave state behind.

## The main rule: stay silent when green

Tests run **without narration**. The protocol:

1. Use the table below to find the single composite target that matches the change.
2. Run **exactly one** command (`make check-*`) — not the individual targets one by one,
   and not the underlying goals separately.
3. **If everything passes, say nothing about the tests.** No list, no counts, no
   "all checks green". Just continue the work or answer the actual question.
4. **If something fails, stop and report to the user:**
   - the category (the make target name),
   - the names of the failing tests or hurl files,
   - one or two lines on the substance of the error,
   - a proposed fix.

   **Do not edit the test. Do not edit the code.** A failure is the user's decision
   point, not a task to complete. Do not paste the full log and do not re-run the
   target "just in case".
5. Do not run a category whose input files have not changed since it last passed.

## Categories

| target | what it checks | requires |
|---|---|---|
| `make fmt-check` | gofmt cleanliness of `cmd/` and `internal/` | — |
| `make vet` | `go vet` over every package | — |
| `make lint` | golangci-lint with the strict `.golangci.yml` | `make tools` once |
| `make test-unit` | unit tests with no database and no docker (handler, service) | — |
| `make test-repo` | the repository layer against a real PostgreSQL (testcontainers) | docker |
| `make test-migrate` | migrations `up → reset → up` in a throwaway container | docker |
| `make test-api` | the HTTP contract through hurl against a running server | docker |
| `make test` | every category | docker |
| `make tools` | installs golangci-lint, checks for hurl and docker | — |
| `make build` / `make clean` | the binary in `build/` | — |

## What to run after what

| changed | one command |
|---|---|
| `internal/handler/**` | `make check-handler` |
| `internal/service/**` | `make check-service` |
| `internal/repository/**` | `make check-repo` |
| `internal/storage/migrations/**` | `make check-migration` |
| `internal/domain/**` | `make check-domain` |
| `internal/cred\|config\|logger\|router\|server/**`, `cmd/app/**` | `make check-infra` |
| `Makefile`, `test/**`, `.golangci.yml`, `AGENTS.md` | `make check-all` |
| only `*.md` (except `AGENTS.md`) | nothing |

The composite targets already include `fmt-check vet lint`, so do not run those separately.

What they expand to:

- `check-handler` = fmt-check vet lint test-unit test-api
- `check-service` = fmt-check vet lint test-unit test-api
- `check-repo` = fmt-check vet lint test-repo test-api
- `check-migration` = fmt-check vet lint test-migrate test-repo test-api
- `check-domain` = `check-all` (every layer depends on these types)
- `check-infra` = fmt-check vet lint test-unit test-api
- `check-all` = fmt-check vet lint test-unit test-migrate test-repo test-api

Why the split is this way: the handler and service layers are covered by unit tests on fake
repositories plus the end-to-end HTTP contract; the repository is only covered against a real
database, because its bugs are SQL, constraints and query plans; a migration additionally runs
the rollback, because a broken `Down` is invisible to every other test.

## Environment

- **docker** is required by `test-repo`, `test-migrate` and `test-api`. Access:
  `usermod -aG docker $USER`, then log in again.
- **hurl** (`https://hurl.dev`) is required by `test-api`.
- **golangci-lint** is installed by `make tools`.
- `make test-repo` can run without docker against an existing server:
  `TEST_DATABASE_URL=postgres://user:pass@host:5432/bron_test make test-repo`.
  Those tests use unique email/phone/token values, so they are idempotent and pass
  against a database that already holds rows. On this machine that URL is
  **`brondb`**, the local development database — do not create a throwaway schema for
  it, and never build one with a temporary Go program.
- `make test-api` has the same escape hatch:
  `TEST_API_DB=external POSTGRES_DB=<empty db> make test-api`.
  Unlike the repository tests, these scenarios write fixed addresses, so the database
  **must be empty** before each run. That is why this target is the one exception to
  "use brondb": point it at a scratch schema or let it start its own container, and
  do not run it against `brondb`.
- `make test-migrate` deliberately has no external-server mode: it runs `goose reset`,
  which drops every table.

## What is covered where

**`test-unit`** (`internal/handler`, `internal/service`, `internal/cred`, `internal/router`,
`internal/config`) — validation and normalisation rules (email, phone with `+7`/`8` prefixes, name,
password), pagination and the limit/offset clamp, translation of errors into the Russian JSON
envelope with the right status, absence of driver text in responses, indistinguishability of "no
such account" from "wrong password", the order of operations in `Register` (cheap validation before
argon2), storing a hash rather than a password, and storage errors propagating unmasked. Plus the
identity plumbing: the role survives signing and verification, a token minted before roles existed
still verifies with an empty role, `RequireRole` answers 200 / 401 / 403, `EnsureAdmin` creates the
row once and never rewrites an unchanged hash, and the admin environment pair is all-or-nothing.

**`test-repo`** (`internal/repository`, build tag `integration`) — user CRUD and soft delete,
COALESCE semantics of a partial update, `updated_at` via the trigger, the named constraints and
their SQLSTATE, the `INET ↔ netip.Addr` round trip for IPv4 and IPv6, `ORDER BY created_at DESC`,
clamping of absurd limit/offset values, refresh-token rotation with replay rejection, session
revocation (including another owner's session), atomicity of a password change together with
session revocation, balances and top-ups. It also asserts that the schema really does reject
garbage (`NOT NULL`, `CHECK`). Since 00002 it covers staff: the employees mirrored into
`principals`, sessions owned by an employee, role resolution for a refreshed staff token, the
`ck_staff_login` / `ck_staff_role` / `ck_principals_kind` checks, a session rejected for an owner
that exists in neither table (`23503`), and that a hard delete cascades through `principals` while a
soft delete does not. 32 tests.

**`test-migrate`** (`internal/storage`, build tag `integration`) — `up → reset → up`: the `Down`
section must actually run and must not leave objects that break a second `up`. That is how a
dollar-quoted function body without `+goose StatementBegin`, and a `DROP TRIGGER` placed after
`DROP TABLE`, were both caught. It also pins the existence of the named constraints and indexes,
because `handler/errors.go` maps errors by constraint name, and asserts that 00002 dropped the index
it replaced. Two more scenarios live here: `TestPrincipalsMirroring` (inserting an owner through
either table or through raw SQL creates its `principals` row, deleting it takes that row and the
sessions with it) and `TestUpgradeFromVersionOne`, which stops at version 1, writes real users and
sessions, then upgrades — proving the backfill covers rows that existed before 00002 and expires
nothing on the way.

**`test-api`** (`test/api/*.hurl`) — the whole contract, 83 requests: input normalisation and the
fact that any stored record is found through any spelling of its identifier; `409 email_taken` /
`phone_taken` without constraint names; an identical `401` for both failed-login branches;
`GET /me` → 200 rather than 302; a partial update leaving other columns alone; `204` on
mutations; soft delete followed by `404`; a password change killing both refresh tokens; `limit`
without `offset`; `limit=18446744073709551615` not taking the process down; unknown JSON members
being rejected; refresh rotation with replay refusal; logout and a repeated logout.

## Code conventions these tests assume

- HTTP transport decoding and `pkg/validate` struct-tag validation/normalization live at the
  `internal/handler` boundary (`decodeAndValidate` / `decodeAndValidateUpdate`). Business rules
  (cross-field invariants, booking date checks, contact-kind checks), pagination clamping,
  credential masking, caching, audit logging, and role-based visibility live in `internal/service`.
  `pkg/validate` returns structured `validate.Error` values (`{Field, Code}`) which
  `handler/errors.go` translates into Russian client messages.
- The password bounds are defined in `pkg/validate/rules.go` (`PasswordMin` / `PasswordMax`).
- Errors reach the client only through `handler.writeError`. Raw driver text, SQLSTATE codes and
  constraint names must never appear in a response body; the mapping lives in
  `handler/errors.go`.
- Successful responses are **unwrapped**: the body is exactly what the service returned. Only
  errors use an envelope.
- A session belongs to a **principal**, not to a user. `principals.id` equals the id of the owning
  row in `users` or `staff`, and `trg_users_principal` / `trg_staff_principal` keep the mirror
  current, so code never writes to `principals` directly. Anything that creates an owner must not
  create a principal row by hand.
- The role lives in the access token, not in a per-request lookup: `cred.Claims.Role`, set by
  `service` from `staff.role` (or `user` for a client). Authorisation is `router.RequireRole`, kept
  separate from `router.Auth` so a route chooses whether to look at roles.
- Logging goes through the global `slog` (`logger.Init` installs the default). A `*slog.Logger`
  is not passed as a parameter.
- Repository methods return bare sentinel errors (`ErrUserNotFound` and friends) with no pgx text
  appended, otherwise that text reaches the client.
