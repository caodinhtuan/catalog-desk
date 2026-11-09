# Go Project Simple — Catalog Desk

A Go catalog management demo with a responsive admin interface, authenticated accounts, role-based access, and real
inventory/order workflows.
The application runs directly on your machine with Go and your host PostgreSQL server. Docker is not used.
Go module path: `catalog-desk`. Internal imports use `catalog-desk/internal/...`; the workspace directory name is independent of the module path.

## Requirements

- Go 1.26 or newer (the module records Go 1.26.0).
- Node.js 24 or newer and npm for building Tailwind CSS.
- PostgreSQL running locally at `localhost:5432`.
- PostgreSQL client tools: `psql` and `createdb`.
- GNU Make for the commands below.

## Setup a new development environment

Run these commands from the repository root:

```sh
cd /var/www/html/go-project-simple
go version
psql --version
go mod download
npm ci
```

Create dedicated databases using your existing local PostgreSQL role. Enter your local password when prompted:

```sh
createdb -h localhost -p 5432 -U postgres -W go_project_simple_dev
createdb -h localhost -p 5432 -U postgres -W go_project_simple_test
```

Run the database creation commands once. If a database already exists, keep it and continue with configuration.
The test database is separate from development data.

Create your local configuration if `.env` does not already exist:

```sh
cp -n .env.example .env
```

Edit `.env` and replace `YOUR_LOCAL_PASSWORD` with your local PostgreSQL password:

```dotenv
DATABASE_URL=postgresql://postgres:YOUR_LOCAL_PASSWORD@localhost:5432/go_project_simple_dev?sslmode=disable
TEST_DATABASE_URL=postgresql://postgres:YOUR_LOCAL_PASSWORD@localhost:5432/go_project_simple_test?sslmode=disable
HTTP_ADDR=127.0.0.1:8080
```

The development environment in this checkout is configured in the ignored `.env` file using the provided local
connection.
`.env` must stay out of version control. URL-encode special characters in database passwords.
`sslmode=disable` is intended for this local connection.

Apply the database migrations:

```sh
make migrate
```

Initialize a fresh production database with RBAC and one administrator:

```sh
# Set BOOTSTRAP_ADMIN_NAME, BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD
# in the private process environment or ignored .env file first.
make seed
```

Bootstrap requires an empty users table and the default migrated action bindings.
It selects granular permissions, creates seven role templates and one named administrator,
and writes an audit record. It creates no business fixtures or demo accounts.
The admin password is required (15+ characters, at most 1024 bytes), has no fallback, and is never logged.
Replaying the same bootstrap preserves passwords, account status and edited grants.
Existing installations must manage users/roles through the application; bootstrap refuses to overwrite them.
Remove the bootstrap password from the environment/`.env` after initialization.
See the [role matrix](docs/rbac/design.md#seed-bootstrap).

For local UI testing, use demo data instead. Set `DEMO_PASSWORD` explicitly (12+ characters), then:

```sh
make seed-demo
make run
```

`make seed-demo` uses `DATABASE_URL` from `.env`; run it only against your local development database after migrations.
Ordinary demo seeding is rejected outside local/development/test or on a database with a production bootstrap audit.
Explicit `make seed-reset` refreshes all application data even in those cases.
An unset `APP_ENV` is treated as local by the demo command; production should set `APP_ENV=production`.
It creates 72 categories, 32 brands, 36 tags, 180 products, 84 customers, 168 addresses, 24 warehouses, 4,320 stock
balances, and 84 orders (28 each in draft, confirmed, and cancelled states). Data includes optional brands, zero-price
products, active/inactive records, multiple addresses, tags, and varied prices and cities.

Rerunning the seeder preserves existing records and avoids duplicating demo orders. Missing demo associations are filled
in again. It does not clear your database. Seeder-only `demo_seed_orders` metadata tracks which orders it created.

Try `/products?page=2`, search products for `Coffee`, categories for `Demo`, or addresses for `Ha Noi`.
All CRUD lists have more than 10 rows to exercise Next/Previous links. Open product/customer/address edit forms to test
populated controls and relationships, and use seeded draft orders to try adding items, confirmation, and cancellation.
Filtering currently uses the list search box; separate status/category filter controls are not implemented.

Migrations are embedded in the Go application and tracked in `schema_migrations`. Repeating `make migrate` skips
already applied migrations. Startup does not automatically apply migrations.
The initial schema lives in `migrations/0001_initial_schema.sql`; `0002_resource_permissions.sql` adds resource permission metadata.
`0003_user_roles.sql` creates/backfills role assignments and mirrors legacy primary-role writes.
`0004_record_data_scopes.sql` adds per-grant scopes, record ownership/assignments and authorization audit.
`0005_granular_authorization.sql` adds server-owned authorization mode and action bindings without changing grants.
Fresh databases apply migrations 0001–0005; use `make migrate` for existing local databases.
New databases apply all three files; existing databases apply pending files only. See [Go migration walkthrough](docs/architecture/database.md#migrations).
Migration history is read once per run. Recorded versions must have matching embedded SQL files; unavailable
versions fail before any migration is executed. The former seven-migration history is no longer auto-adopted.
For a fresh project, use a new database; an existing database requires its matching migration files.
Manually imported schemas without migration tracking are not auto-adopted.

## Run the project

```sh
make run
```

`make run` builds Tailwind CSS and the form interaction module before starting Go. The admin interface uses Tailwind CSS
v4 with a responsive
sidebar, active navigation, data tables, and shared form/error styles.

Open <http://127.0.0.1:8080>. Stop the server with `Ctrl+C`.
Check database connectivity through the health endpoint:

```sh
curl --fail http://127.0.0.1:8080/healthz
```

A healthy response is `ok`. To use a different port:

```sh
make run HTTP_ADDR=127.0.0.1:8081
```

Go loads `.env` automatically for web, migrations and seeding, whether invoked directly or through Make.
It searches the current directory and project ancestors, stopping at `go.mod`. A missing file is allowed;
process environment variables take precedence, including explicitly empty values. Make does not parse `.env`.
Use single quotes for literal passwords containing `$`, `#` or spaces; do not use Make-style `$$` or `\#` escapes:

```dotenv
DEMO_PASSWORD='YourLiteral#Password$123'
```

Run directly from the project root without sourcing `.env`:

```sh
go run ./cmd/web -migrate
npm run build
go run ./cmd/web
```

## Useful commands

| Command                                          | Purpose                                                       |
|--------------------------------------------------|---------------------------------------------------------------|
| `go mod download`                                | Download Go dependencies.                                     |
| `npm ci`                                         | Install the locked Tailwind CSS build dependencies.           |
| `make assets`                                    | Build CSS and JavaScript assets.                              |
| `make css`                                       | Build and minify Tailwind CSS.                                |
| `make css-watch`                                 | Rebuild CSS when templates or source styles change.           |
| `make migrate`                                   | Apply pending migrations to `DATABASE_URL`.                   |
| `make seed`                                      | Bootstrap RBAC and one administrator on a fresh database.    |
| `make seed-demo`                                 | Add explicit local demo users and business fixtures.         |
| `make run`                                       | Start the web server.                                         |
| `./bin/air -c .air.toml`                          | Build frontend + Go and restart automatically when source changes (local Air binary required). |
| `make test`                                      | Run unit and database integration tests.                      |
| `make check`                                     | Run `go vet` and the full test suite with Go's race detector. |
| `make build`                                     | Build the executable at `bin/web`.                            |
| `gofmt -w cmd internal migrations/migrations.go` | Format Go source code.                                        |

Go integration tests load `.env` through the shared test helper and use only `TEST_DATABASE_URL`.
This works with `go test`, `make test` and `make check`. Integration tests create a unique schema per test,
apply migrations, and remove that schema afterward. Use only a dedicated disposable test database;
the test role needs permission to create schemas. If `TEST_DATABASE_URL` is unset, integration tests are skipped.

To run only the transactional business tests:

```sh
make test TEST_ARGS='-v ./test/service'
```

Edit templates under `internal/web/view/templates/**/*.gohtml`. Shared styles live in `frontend/styles/`, and client
validation lives in `frontend/src/components/forms.ts`. `make assets` generates the embedded files under
`internal/web/view/static/`. Do not edit those generated assets manually.
See the [Tailwind CLI documentation](https://tailwindcss.com/docs/installation/tailwind-cli).

For automatic reload, run `./bin/air -c .air.toml` (or `air -c .air.toml` when installed on PATH). Air runs `make build`
on startup and after source changes: TypeScript typecheck, CSS/scripts/favicon generation, Go compile, then starts
`bin/web`. It watches Go, templates, frontend sources, SQL, JSON, `.env`, Go module files and Makefile. Generated
static files and `bin/`, `tmp/`, `node_modules/` are excluded to prevent rebuild loops. Build failures stop the old
server so a stale executable cannot silently remain in use. Go loads `.env`; Air does not source it through a shell.
Restart Air once after editing its configuration. SQL changes rebuild embedded migrations; apply them with `make migrate`.

Without Air, `make css-watch` rebuilds only CSS and the embedded Go server still needs a manual rebuild/restart.
No Node server is required at runtime. Run `npm ci` before starting Air and after changing dependencies.

To run a compiled binary with your local configuration:

```sh
make build
./bin/web
```

Users can now receive multiple roles from the account editor. Permissions combine across assignments; `users.role`
remains the compatibility/display primary role. Account changes revoke sessions. Record-level scopes are enforced by repositories and transaction guards in
[06C](docs/plans/dynamic_rbac/implementation.md#06c). Administrators manage ownership/assignments at `/data-access` and grant scopes
in role forms. Existing legacy grants retain scope `all`; old records have no guessed owner. Mapping those records
and removing broad grants are deliberate rollout steps. [06D](docs/plans/dynamic_rbac/implementation.md#06d) adds resource wildcards,
action bindings and a checked cutover at `/authorization`; granular mode ignores legacy grants. Unified sidebar/action
checks and optional versioned Redis cache are implemented in [06E–06F](docs/plans/dynamic_rbac/implementation.md#06e).
Browser, data mapping and staging readiness gates remain open in [Plan 06](docs/plans/dynamic_rbac/plan-06-dynamic-rbac.md).

## Sign in and demonstrate access

After `make migrate` and `make seed-demo`, open <http://127.0.0.1:8080/login>.

| Demo account | Role |
|---|---|
| `admin@catalogdesk.demo` | Administrator: all registered actions and access administration. |
| `manager@catalogdesk.demo` | Operations manager: business operations without deletion or access administration. |
| `viewer@catalogdesk.demo` | Operations auditor: read-only business access and own profile. |
| `catalog@catalogdesk.demo` | Catalog editor: create/update products, categories, brands and tags. |
| `sales@catalogdesk.demo` | Sales operator: customers, addresses and order processing. |
| `inventory@catalogdesk.demo` | Inventory operator: stock adjustment and product/warehouse lookup. |
| `member@catalogdesk.demo` | Member: own profile only, waiting for a business role. |

The initial demo password comes only from `DEMO_PASSWORD`; there is no built-in password.
Existing accounts/passwords/roles are preserved on subsequent demo seeds.
Fresh demo databases use the production role templates. On older local databases, existing grants/mode
are preserved; accounts for missing new role templates are skipped. Reset only a disposable local DB to rebuild the full fixture matrix.

- `/register`: creates a Member (`viewer` code). On freshly bootstrapped databases it has only profile permissions;
  a workspace administrator assigns business roles after onboarding.
- Password fields have an accessible show/hide toggle on login, register and account forms.
- `/profile`: personal details, email and password changes.
- `/settings`: workspace identity, support email and low-stock threshold (Admin).
- `/users`: account creation, role CRUD, active/inactive status and password resets (Admin).
- `/permissions`: RBAC permission catalog CRUD and role assignments (Admin).
- Paginated lists default to 10 rows; choose 10, 20, 50 or 100 rows per page.
- The header/login controls switch light/dark theme and language. Preferences persist on the account or guest cookies.
- English/Vietnamese are bundled. Add other JSON language packs via `LOCALES_DIR` and restart; no rebuild is needed
  for external packs. The language menu updates from the discovered packs automatically.

Implementation and extension guides:

- [Documentation navigation và plans theo module](docs/README.md)

- [Luồng xử lý web, router và components](docs/architecture/README.md#go-flow)
- [Kiến trúc Go web ưu tiên tốc độ và tài nguyên](docs/performance/overview.md#principles)
- [Frontend layouts, list/form/detail and validation](docs/frontend/README.md#frontend)
- [Accounts, demo credentials and RBAC](docs/rbac/design.md#accounts)
- [Permission codes and frontend policy labels](docs/security/policy.md)
- [Add Japanese, Russian, Serbian or another locale](docs/frontend/README.md#localization)

## Try a complete workflow

1. Create a category, optional brand/tags, and a product. Prices use integer VND.
2. Create a customer and an address belonging to that customer.
3. Create a warehouse and receive stock from the Inventory page.
4. Create a draft order with the customer, warehouse, and delivery address.
5. Add products and quantities. Set an item's quantity to zero to remove it.
6. Confirm the order to deduct stock. Insufficient stock leaves the order unchanged.
7. Cancel a confirmed order to restore stock. Cancelling a draft does not change stock.

Repeated confirmation/cancellation does not apply stock twice. Stock adjustments use request keys to prevent
duplicate movements on retries. Existing order items keep their original SKU, name, and price snapshots;
orders retain a copy of delivery details. Cancelled orders cannot be confirmed again.

## Features and routes

- CRUD with validation, search, and pagination for categories, brands, tags, products, customers, customer addresses,
  and warehouses.
- Product/tag associations saved transactionally.
- Inventory balances and stock adjustments with nonnegative balance checks.
- Draft order items, totals, confirmation, cancellation, and stock movement history in the database.
- HTML forms protected by CSRF tokens, parameterized SQL, request timeouts, and graceful HTTP shutdown.

| Method        | Route                                         | Behavior                                           |
|---------------|-----------------------------------------------|----------------------------------------------------|
| `GET`         | `/`                                           | Dashboard and workflow guide.                      |
| `GET`         | `/healthz`                                    | Database health check.                             |
| `GET`         | `/{resource}`                                 | Searchable list with pagination.                   |
| `GET`         | `/{resource}/new`                             | Create form.                                       |
| `POST`        | `/{resource}`                                 | Validate and create.                               |
| `GET`         | `/{resource}/{id}` or `/{resource}/{id}/edit` | Separate read-only detail or authorized edit form. |
| `POST`        | `/{resource}/{id}`                            | Validate and update.                               |
| `POST`        | `/{resource}/{id}/delete`                     | Delete, respecting foreign key restrictions.       |
| `GET`, `POST` | `/inventory`                                  | View balances or record an adjustment.             |
| `GET`         | `/orders`, `/orders/new`, `/orders/{id}`      | List, create form, and order details.              |
| `POST`        | `/orders`                                     | Create a draft.                                    |
| `POST`        | `/orders/{id}/items`                          | Add, update, or remove an item.                    |
| `POST`        | `/orders/{id}/confirm`, `/orders/{id}/cancel` | Change order status and stock transactionally.     |

`{resource}` is one of `categories`, `brands`, `tags`, `products`, `customers`, `customer_addresses`, or `warehouses`.
Successful submissions redirect; invalid CRUD fields return inline errors with HTTP 422. Missing records return 404;
blocked deletion returns 409. Inventory displays up to 200 balances.

## Project structure

```text
.
├── cmd/web/                         # Thin entry point + run.go (startup/migration/cleanup)
├── cmd/seed/                        # Thin entry point + run.go (seed/reset/cleanup)
├── frontend/                        # TypeScript, Tailwind styles and asset build
├── internal/
│   ├── security/                    # Password hashing and policy codes
│   ├── i18n/                        # Discovered JSON language packs and English fallback
│   ├── config/                      # Environment configuration
│   ├── database/postgres.go         # Configured PostgreSQL pool and bounded startup Ping
│   ├── server/                      # HTTP lifecycle, route composition, assets, health
│   ├── logger/                      # Injected slog logger (text/JSON)
│   ├── modules/identity/            # Login, account, session and RBAC
│   ├── modules/catalog/             # Catalog HTTP and typed resource adapters
│   ├── modules/orders/              # Order controller/routes/use cases/repositories
│   ├── modules/inventory/           # Stock adjustment, balance/movement repositories
│   ├── model/                       # Typed entities, inputs and shared domain errors
│   ├── repository/                  # SQL and mapping by database object/table
│   ├── seed/                        # Repeatable catalog, inventory, and order fixtures
│   └── web/                         # Shared HTTP platform
│       ├── workspace/               # Dashboard and settings
│       ├── middleware/ / shared/    # Request protection and shared response/view code
│       └── view/                    # Embedded templates and generated static assets
├── test/                            # All Go tests and isolated database fixtures
├── migrations/                      # Embedded SQL and migration tracking
├── .env.example                     # Configuration template
├── Makefile                         # Local development commands
├── package.json                     # Tailwind build/watch commands
├── package-lock.json                # Reproducible frontend dependencies
├── go.mod
└── go.sum
```

The structure separates HTTP concerns, SQL persistence, and business rules while keeping the application small enough
to study. Templates and CSS are embedded, so the binary does not need a separate assets directory at runtime.

The catalog portion originated from
`/var/www/html/rust-simple/apps/catalog-api/migrations/v2/0001_catalog_schema.sql` and is now consolidated with
accounts, preferences, RBAC and permission definitions in a single initial schema.
Setup uses this repository's baseline and does not require the Rust checkout. The schema preserves foreign key,
uniqueness, status, amount, and stock constraints. Most timestamps are UTC text; `product_tags.created_at` is
`TIMESTAMPTZ`.
Update queries explicitly maintain `updated_at`.

## Learning goals and scope

Study `net/http`, `html/template`, `database/sql` with pgx, Go structs and errors, context cancellation,
SQL transactions, row locks, and `testing`/`httptest`. Start with category CRUD, then trace an order confirmation
through the handler, service, and database transaction.

The project supports customer-facing local demonstrations and remains useful for studying Go. Authentication, RBAC,
profile/settings, theme preferences and extensible locales are implemented. Payments, email delivery, public
registration, deployment configuration and a separate frontend application are outside the current scope.

Object/table ownership: [docs/architecture/database.md](docs/architecture/database.md#object-map). All Go tests and
fixtures: [test/README.md](test/README.md).

### Reset database and seed again

```sh
make seed-reset
# Equivalent when DATABASE_URL is already exported:
go run ./cmd/seed -reset
```

This deletes all application data in the current schema selected by `DATABASE_URL`, recreates tables and identity
counters, applies migrations, and seeds fresh demo data (including default accounts, roles and settings). Stop the web
server before resetting. Unrelated tables are preserved; external dependencies block the reset rather than being removed
with CASCADE. The reset and seed run in one transaction: any failure rolls back the original data. Normal `make seed-demo` preserves existing records. Explicit reset also works with `APP_ENV=production` and on bootstrapped databases.
It replaces existing users/passwords/grants/audit/sessions with the full demo dataset: seven role templates,
seven demo users, catalog, stock and 84 orders. Set `DEMO_PASSWORD` first; old bootstrap credentials are removed.
Reset takes precedence over `-mode`; no separate bootstrap is needed afterward.

MVC and account/RBAC organization: [docs/architecture/README.md](docs/architecture/README.md#modules).

Server lifecycle and configuration: [docs/architecture/README.md](docs/architecture/README.md#server). Config groups are
HTTP, Database and Logging; new timeout/pool/log settings are documented in `.env.example`. Runtime URLs and commands
are unchanged. `/healthz` checks PostgreSQL with its own short timeout; request logs include a generated X-Request-ID,
status and duration. Redis is not required.

## Metrics and cache operations

Configure `METRICS_USERNAME` and `METRICS_PASSWORD` in `.env`, then restart the app.
See [Prometheus setup, metrics and scrape verification](docs/operations/README.md#prometheus-metrics).
Optional Redis setup, outbox monitoring and rollback are in the [business cache runbook](docs/operations/README.md#business-cache).

For topic guides and implementation history, start at [docs/README.md](docs/README.md).
