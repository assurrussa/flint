.DEFAULT_GOAL := help

GO ?= go
NPM ?= npm
GOLANGCI_LINT_VERSION ?= v2.15.0
GOLANGCI_LINT_DIR := .cache/tools/golangci-lint/$(GOLANGCI_LINT_VERSION)
GOLANGCI_LINT ?= $(or $(wildcard $(GOLANGCI_LINT_DIR)/golangci-lint),golangci-lint)
GOLANGCI_LINT_CMD = $(if $(findstring /,$(GOLANGCI_LINT)),$(abspath $(GOLANGCI_LINT)),$(GOLANGCI_LINT))
GO_PACKAGES := ./...
GO_INTEGRATIONS := $(sort $(dir $(wildcard integrations/*/go.mod)))
# The formatter skips testdata directories unless their contents are passed explicitly.
GO_FORMAT_PATHS := . $(wildcard examples/starter/web/testdata/*) testdata/backoffice testdata/office/main.go
PORT ?=
EXTRA ?= 1
GOWEBSOCKET ?= v0.4.0
FLINT_RELEASE_VERSION ?= 1.0.0
FLINT_ASSETS_DIR ?= ../flint-assets

# Keep browser fixtures local even when the checkout has a configured starter.
BROWSER_ENV = DB_WRITE_URL= DB_READ_HOSTS= FLINT_SSO_ISSUER= FLINT_OIDC_ISSUER= FLINT_AUTH_MAILER= \
	FLINT_EMAIL_VERIFICATION=off FLINT_SOCIAL_PROVIDERS= FLINT_REALTIME=false MAIL_MAILER=log QUEUE_CONNECTION=sync
BROWSER_ASSETS = [ "$${FLINT_TEST_BROWSER_ASSETS_READY:-0}" = 1 ] || $(NPM) --prefix examples/starter/web run build
# Expand in the same recipe shell as all profiles that use these binaries.
# Each Playwright server still creates its own database, credentials and storage.
PREPARE_BROWSER = set -eu; \
	case "$${TMPDIR:-/tmp}" in /*) ;; *) export TMPDIR="$$PWD/$$TMPDIR" ;; esac; \
	fixture=$$(mktemp -d "$${TMPDIR:-/tmp}/flint-check.XXXXXXXX"); \
	trap 'rm -rf "$$fixture"' EXIT; \
	trap 'exit 130' INT; trap 'exit 143' TERM; \
	$(BUILD_BROWSER)
BUILD_BROWSER = $(BROWSER_ASSETS); export FLINT_TEST_BROWSER_ASSETS_READY=1; \
	if [ -z "$${FLINT_TEST_STARTER_BIN:-}" ]; then \
	  $(GO) -C examples/starter build -o "$$fixture/starter" .; \
	  export FLINT_TEST_STARTER_BIN="$$fixture/starter"; \
	fi; \
	$(GO) -C examples/starter test -c -o "$$fixture/fixtures.test" .; \
	export FLINT_TEST_FIXTURE_BIN="$$fixture/fixtures.test"
BROWSER_STANDARD = $(BROWSER_ENV) NPM="$(NPM)" python3 -B scripts/parallel_browser.py standard
BROWSER_REQUIRED = $(BROWSER_ENV) NPM="$(NPM)" python3 -B scripts/parallel_browser.py required
BROWSER_ACCOUNTS = $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:accounts
BROWSER_DIRECTORY = $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:directory
BROWSER_TRANSLATIONS = $(BROWSER_ENV) NPM="$(NPM)" python3 -B scripts/parallel_browser.py translations
BROWSER_RELATIONS = $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:relations
BROWSER_WIZARD = $(BROWSER_ENV) FLINT_TEST_WIZARD=memory $(NPM) --prefix examples/starter/web run test:browser
BROWSER_WIZARD_DRAFTS = $(BROWSER_ENV) FLINT_TEST_WIZARD=draft $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MODEL_FIELDS = $(BROWSER_ENV) FLINT_TEST_MODEL_FIELDS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_INSPECTOR = $(BROWSER_ENV) FLINT_TEST_INSPECTOR=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_ORDERS = $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:orders
BROWSER_ACTIONS = $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:actions
# Start fresh directory fixtures to stay within the normal owner sign-in limits.
BROWSER_POSTS = $(BROWSER_ENV) FLINT_TEST_POSTS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_IMPORTS = $(BROWSER_ENV) FLINT_TEST_IMPORTS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_OPERATIONS = $(BROWSER_ENV) FLINT_TEST_OPERATIONS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_TELEMETRY = $(BROWSER_ENV) GO="$(GO)" NPM="$(NPM)" python3 -B scripts/test-telemetry.py
BROWSER_MCP_COMMANDS = $(BROWSER_ENV) FLINT_TEST_MCP_COMMANDS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MCP = $(BROWSER_ENV) FLINT_TEST_MCP=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MCP_REMOTE = $(BROWSER_ENV) FLINT_TEST_MCP_REMOTE=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MCP_REMOTE_PROPOSALS = $(BROWSER_ENV) FLINT_TEST_MCP_REMOTE=1 FLINT_TEST_MCP_REMOTE_PROPOSALS=1 \
	$(NPM) --prefix examples/starter/web run test:browser
BROWSER_MCP_PROPOSALS = $(BROWSER_ENV) FLINT_TEST_MCP=1 FLINT_TEST_MCP_PROPOSALS=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MONITORING = $(BROWSER_ENV) FLINT_TEST_MONITORING=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_MESSAGES = $(BROWSER_ENV) FLINT_TEST_MESSAGES=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_NOTIFICATIONS = (cd examples/starter && $(BROWSER_ENV) FLINT_INDEPENDENT_AUTH=false sh web/test-notification-preferences.sh)

.PHONY: help minimal-react minimal-vue starter-init starter-assets starter-react starter-vue test-dokploy-mcp \
	starter-inspector-react starter-inspector-vue \
	deps lint-install browser-install ui-build ui-check-generated release-assets-local test vet tidy generate fmt fmt-check lint lint-fix \
	test-ui test-browser-minimal test-browser test-browser-accounts test-browser-directory test-browser-relations test-browser-orders test-browser-sections test-browser-sections-sql test-browser-sections-matrix test-browser-batch-edit-matrix test-browser-actions test-browser-imports test-browser-operations test-telemetry test-browser-inspector test-browser-model-fields test-browser-wizard test-browser-monitoring test-browser-messages \
	test-browser-mcp test-datagrid test-starter-uploads test-starter-video test-integration-db test-realtime test-echo test-notifications test-consumer check check-all check-common

help:
	@printf '%s\n' \
	  'Local: minimal-react, minimal-vue [EXTRA=0 hides About] [PORT=8001]' \
	  'Full starter: starter-assets, starter-init (fresh SQLite only), starter-react, starter-vue [PORT=8001]' \
	  'Disposable SQL Inspector: starter-inspector-react (17821), starter-inspector-vue (17822) [PORT=8001]' \
	  'Set up checks: deps, docs-deps, lint-install, browser-install' \
	  'Independent sections: test-browser-sections (SQLite), test-browser-sections-sql (PostgreSQL + MySQL), test-browser-sections-matrix (all 6 cells)' \
	  'Packaged action forms: test-browser-action-forms (SQLite), test-browser-action-forms-sql (PostgreSQL + MySQL), test-browser-action-forms-matrix (all 6 cells)' \
	  'check-fast: run check-fast-go and check-fast-ui locally, without browsers or external services' \
	  'Local gate: check (Go, formatting, lint, UI build, Chromium, SQLite)' \
	  'Root package coverage: coverage-root (SQLite), coverage-all (all modules, SQL fixtures and Redis)' \
	  'Session renewal: test-sso (local TLS issuer, React and Vue)' \
	  'Optional queue and scheduler examples: test-health, test-analytics' \
	  'Documentation: docs-deps, docs-check, docs-check-links, docs-check-api, docs-test-examples, docs-api' \
	  'Documentation site: docs-build, docs-test-site, docs-preview' \
	  'Context7: docs-context7-schema, docs-context7-sample (public), docs-context7 (live retrieval, FLINT_REPORT_DIR required)' \
	  'First login in the official Laravel Go template: test-first-login, test-sqlite-quickstart, docs-test-install' \
	  'Generated page and widget policies in React and Vue: test-generated-components' \
	  'Compare public Go and SDK contracts: FLINT_API_BASE=<commit> check-api (test-api-consumers for browsers)' \
	  'Client compatibility: test-client-compatibility (React/Vue, previous/current dist, read-only/editable sellers)' \
	  'Upgrade an installed consumer: FLINT_TEST_UPGRADE_FROM=<commit> test-upgrade' \
	  'Release verification: verify-release [VERSION=1.0.0-rc.3]. Individual suites: release-check, test-upgrade-matrix, test-integrations, test-real-media, rehearse-rc' \
	  'Opt-in local measurements: profile (server, imports, React and Vue), profile-orders (PostgreSQL and MySQL)' \
	  'Browser and consumer targets: test-browser-minimal, test-browser, test-browser-accounts, test-browser-directory, test-browser-relations, test-browser-orders, test-browser-actions, test-browser-batch-edit-matrix, test-browser-imports, test-browser-operations, test-telemetry, test-browser-inspector, test-browser-model-fields, test-browser-wizard, test-browser-mcp, test-browser-monitoring, test-browser-messages, test-notifications, test-datagrid, test-accessibility, test-components, test-backoffice, test-consumer' \
	  'Optional integration checks: test-starter-uploads, test-starter-video, test-integration-db, test-realtime, test-echo' \
	  'Dokploy MCP environment (Compose CLI only): test-dokploy-mcp' \
	  'Fix or update Go files: fmt, lint-fix, tidy, generate' \
	  'check: Go tests (including SQLite), vet, format, lint, UI and browser; check-all: also require external SQL fixtures (or check-all-docker via Docker)' \
	  'Rebuild local UI dist and npm SDK packages after UI changes: ui-build' \
	  'Stage flint-assets Go module and 4 npm packages locally (no GitHub Actions needed): release-build VERSION=1.0.0-rc.3' \
	  'Verify generated assets and SDK: ui-check-generated'

minimal-react minimal-vue:
	@set -eu; \
	  client=$(@:minimal-%=%); \
	  if [ ! -f "ui/dist/$$client/flint-manifest.json" ]; then \
	    printf 'Missing ui/dist/%s/flint-manifest.json. Run make ui-build first.\n' "$$client" >&2; exit 1; \
	  fi; \
	  if [ -z "$${FLINT_MINIMAL_PASSWORD:-}" ]; then \
	    FLINT_MINIMAL_PASSWORD=$$(openssl rand -hex 16); \
	    printf 'Local preview password: %s\n' "$$FLINT_MINIMAL_PASSWORD"; \
	  fi; \
	  export FLINT_MINIMAL_PASSWORD; \
	  port="$(PORT)"; port=$${port:-$${FLINT_MINIMAL_PORT:-8000}}; \
	  printf 'Open http://127.0.0.1:%s\n' "$$port"; \
	  FLINT_MINIMAL_PORT="$$port" FLINT_MINIMAL_CLIENT="$$client" FLINT_MINIMAL_EXTRA=$(EXTRA) \
	    exec $(GO) run ./examples/minimal

starter-init:
	@cd examples/starter && set -eu; \
	  if [ -e .env ] || [ -L .env ] || [ -e starter.sqlite ] || [ -L starter.sqlite ]; then \
	    printf '%s\n' 'Existing starter .env or SQLite database; not overwriting or seeding it.' >&2; exit 1; \
	  fi; \
	  export APP_BASE_PATH="$$PWD" APP_ENV=local DATABASE_URL=sqlite:./starter.sqlite DB_WRITE_URL= DB_READ_HOSTS=; \
	  export FLINT_INDEPENDENT_AUTH=true FLINT_REALTIME=false MAIL_MAILER=log QUEUE_CONNECTION=sync; \
	  key=$$($(GO) run . key:generate --show); \
	  (umask 077; set -C; { sed '/^APP_KEY=/d' .env.example && printf 'APP_KEY=%s\n' "$$key"; } > .env); \
	  export APP_KEY="$$key"; \
	  $(GO) run . migrate; \
	  $(GO) run . db:seed

starter-assets:
	$(NPM) --prefix examples/starter/web ci
	$(NPM) --prefix examples/starter/web run build

starter-inspector-react starter-inspector-vue:
	@exec python3 -B scripts/preview-inspector.py $(@:starter-inspector-%=%)

starter-react starter-vue:
	@cd examples/starter && set -eu; \
	  client=$(@:starter-%=%); \
	  if [ ! -f "../../ui/dist/$$client/flint-manifest.json" ]; then \
	    printf 'Missing ui/dist/%s/flint-manifest.json. Run make ui-build first.\n' "$$client" >&2; exit 1; \
	  fi; \
	  if [ ! -f .env ] || [ ! -s web/dist/host.js ]; then \
	    printf '%s\n' 'Run make starter-assets and, for a fresh checkout, make starter-init.' >&2; exit 1; \
	  fi; \
	  if [ -n "$(PORT)" ]; then export SERVER_PORT="$(PORT)" APP_URL="http://127.0.0.1:$(PORT)"; fi; \
	  set --; \
	  if revision=$$(git rev-parse --verify HEAD 2>/dev/null); then \
	    branch=$$(git branch --show-current | base64 | tr -d '\n'); \
	    stamp=github.com/assurrussa/flint/internal/buildversion; \
	    set -- -ldflags "-X $$stamp.sourceRevision=$$revision -X $$stamp.sourceBranchBase64=$$branch"; \
	  fi; \
	  FLINT_CLIENT="$$client" SERVER_HOST=127.0.0.1 exec $(GO) run "$$@" . serve

deps:
	$(NPM) --prefix ui ci
	$(NPM) --prefix examples/starter/web ci

lint-install:
	GO="$(GO)" GOLANGCI_LINT_VERSION="$(GOLANGCI_LINT_VERSION)" GOLANGCI_LINT_DIR="$(CURDIR)/$(GOLANGCI_LINT_DIR)" python3 -B scripts/install_golangci_lint.py

browser-install:
	cd examples/starter/web && $(NPM) exec -- playwright install chromium

ui-build:
	$(NPM) --prefix ui run build
	$(NPM) --prefix ui run pack-sdk

.PHONY: verify-release release-build release-publish
verify-release:
	@GO="$(GO)" NPM="$(NPM)" GOLANGCI_LINT="$(GOLANGCI_LINT_CMD)" python3 -B scripts/verify_release.py

release-build:
	@GO="$(GO)" NPM="$(NPM)" python3 -B scripts/verify_release.py --build-only

# Compatibility with the previous staging target. Keep its explicit output path.
release-assets-local:
	@VERSION="$(FLINT_RELEASE_VERSION)" GO="$(GO)" NPM="$(NPM)" python3 -B scripts/verify_release.py --build-only --out "$(FLINT_ASSETS_DIR)"

# Explicit macOS release only. GitHub uses SSH, npm uses the Keychain when needed.
release-publish:
	@python3 -B scripts/local_release.py --version "$${VERSION:?supply VERSION}" --report "$${REPORT:?supply REPORT}" --publish

ui-check-generated:
	sh ui/tools/check-generated.sh "$(NPM)"

test:
	GO="$(GO)" python3 -B scripts/go_modules.py test

vet:
	GO="$(GO)" python3 -B scripts/go_modules.py vet

tidy:
	$(GO) mod tidy
	$(GO) -C examples/starter mod tidy

generate:
	$(GO) generate $(GO_PACKAGES)
	$(GO) -C examples/starter generate $(GO_PACKAGES)

fmt:
	$(GOLANGCI_LINT) fmt $(GO_FORMAT_PATHS)

test-ui:
	@NPM="$(NPM)" python3 -B scripts/check_fast.py full-ui

fmt-check:
	$(GOLANGCI_LINT) fmt --diff $(GO_FORMAT_PATHS)

lint:
	GOLANGCI_LINT="$(GOLANGCI_LINT_CMD)" python3 -B scripts/go_modules.py lint

lint-fix:
	$(GOLANGCI_LINT) run -v --fix --timeout=5m $(GO_PACKAGES)
	cd examples/starter && $(GOLANGCI_LINT_CMD) run --config ../../.golangci.yml -v --fix --timeout=5m $(GO_PACKAGES)

test-browser-minimal:
	@set -eu; \
	  fixture=$$(mktemp -d "$${TMPDIR:-/tmp}/flint-minimal.XXXXXXXX"); \
	  trap 'rm -rf "$$fixture"' EXIT; \
	  trap 'exit 130' INT; trap 'exit 143' TERM; \
	  $(GO) build -o "$$fixture/minimal" ./examples/minimal; \
	  GO="$(GO)" python3 -B scripts/test_office.py prepare "$$fixture"; \
	  FLINT_TEST_OFFICE="$$fixture" \
	  FLINT_TEST_MINIMAL_BIN="$$fixture/minimal" FLINT_MINIMAL_PASSWORD="$$(openssl rand -hex 24)" \
	    $(BROWSER_ENV) $(NPM) --prefix examples/starter/web run test:browser -- \
	    --config playwright.minimal.config.js --output "$$fixture/results"; \
	  python3 -B scripts/test_office.py verify "$$fixture"

# Test servers use temporary SQLite databases unless given dedicated browser fixtures.
test-browser:
	$(BROWSER_ASSETS)
	$(BROWSER_STANDARD)

test-browser-accounts:
	$(BROWSER_ASSETS)
	$(BROWSER_ACCOUNTS)

test-browser-directory:
	@$(PREPARE_BROWSER); $(BROWSER_DIRECTORY); $(BROWSER_POSTS)

test-browser-relations:
	@$(PREPARE_BROWSER); $(BROWSER_RELATIONS)

test-browser-orders:
	@$(PREPARE_BROWSER); $(BROWSER_ORDERS)

test-browser-sections:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines sqlite sections

test-browser-sections-sql:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines sql sections

test-browser-sections-matrix:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines all sections
	$(BROWSER_TRANSLATIONS)

.PHONY: check-section-sql-fixtures check-action-form-sql-fixtures test-browser-action-forms test-browser-action-forms-sql test-browser-action-forms-matrix
check-section-sql-fixtures:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --preflight-only --engines sql sections

check-action-form-sql-fixtures:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --preflight-only --engines sql action-forms

test-browser-actions:
	@$(PREPARE_BROWSER); $(BROWSER_ACTIONS)

test-browser-action-forms:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines sqlite action-forms

test-browser-action-forms-sql:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines sql action-forms

test-browser-action-forms-matrix:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines all action-forms

test-browser-batch-edit-matrix:
	GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines all batch-edit

test-browser-imports:
	@$(PREPARE_BROWSER); $(BROWSER_IMPORTS)

test-browser-wizard:
	@$(PREPARE_BROWSER); $(BROWSER_WIZARD); $(BROWSER_WIZARD_DRAFTS)

test-browser-model-fields:
	@$(PREPARE_BROWSER); $(BROWSER_MODEL_FIELDS)

test-browser-inspector:
	@$(PREPARE_BROWSER); $(BROWSER_INSPECTOR)

test-telemetry:
	@$(PREPARE_BROWSER); $(BROWSER_TELEMETRY)

test-browser-operations:
	@$(PREPARE_BROWSER); $(BROWSER_OPERATIONS)

test-browser-mcp:
	@$(PREPARE_BROWSER); \
	  $(BROWSER_MCP); $(BROWSER_MCP_PROPOSALS); $(BROWSER_MCP_REMOTE); \
	  $(BROWSER_MCP_REMOTE_PROPOSALS); $(BROWSER_MCP_COMMANDS)

test-browser-monitoring:
	@$(PREPARE_BROWSER); $(BROWSER_MONITORING)

test-browser-messages:
	$(BROWSER_ASSETS)
	$(BROWSER_MESSAGES)

.PHONY: profile
profile:
	GO="$(GO)" NPM="$(NPM)" python3 -B scripts/profile_flint.py

.PHONY: profile-orders
profile-orders:
	GO="$(GO)" python3 -B scripts/profile_orders.py

.PHONY: test-client-compatibility
test-client-compatibility:
	$(BROWSER_ASSETS)
	GO="$(GO)" NPM="$(NPM)" python3 -B scripts/test-client-compatibility.py

.PHONY: docs-deps docs-check docs-check-links docs-test-examples docs-api docs-check-api docs-build docs-test-site docs-preview
docs-deps:
	$(NPM) --prefix site ci

docs-build:
	$(NPM) --prefix site run build

docs-test-site: docs-build
	$(NPM) --prefix site test

docs-preview: docs-build
	$(NPM) --prefix site run preview

docs-check: docs-check-links docs-check-api docs-test-examples

docs-check-links:
	$(NPM) --prefix site run check
	python3 -B scripts/test_context7_check.py

.PHONY: docs-context7-schema docs-context7-sample docs-context7
docs-context7-schema:
	node site/schema.mjs

docs-context7-sample:
	python3 -B scripts/context7_check.py --sample

docs-context7:
	@test -n "$$FLINT_REPORT_DIR" || { echo 'Set FLINT_REPORT_DIR to the report directory.' >&2; exit 1; }
	python3 -B scripts/context7_check.py --report "$$FLINT_REPORT_DIR/context7.json"

.PHONY: test-analytics test-health test-orders
test-analytics:
	FLINT_TEST_ANALYTICS_BROWSER=1 $(GO) -C integrations/analytics test -mod=readonly -count=1 -run '^Test(ReportRestart|ConnectionsBrowser)$$' -v .

test-health:
	FLINT_TEST_HEALTH_BROWSER=1 $(GO) -C examples/health test -mod=readonly -count=1 ./...

# Go package discovery omits testdata. Both matrices run this tutorial explicitly.
test-orders:
	$(GO) test -count=1 -v ./testdata/docs/orders

# The shared matrix already covers Orders, Health, Analytics, the full
# application suites and all Node tests.
.PHONY: verify-docs
verify-docs: docs-check-links docs-check-api
	$(GO) test -count=1 ./testdata/docs/office ./testdata/docs/guides
	python3 -B scripts/docs-ui.py --browser

docs-test-examples: test-health test-analytics
	$(GO) test -count=1 ./testdata/docs/office ./testdata/docs/orders ./testdata/docs/guides ./examples/minimal ./examples/laravel-resource ./internal/apicheck
	$(GO) test -count=1 -run '^(TestMakeResource.*|TestResourceModules)$$' ./internal/commands
	$(GO) test -count=1 -run '^(TestModelWithHostAuth|ExampleModel|TestArtisanCLICommandsDiscoveryDoctorAndGeneratedCodeCompilation)$$' .
	$(GO) -C examples/starter test -count=1 ./bootstrap ./posts
	$(GO) -C examples/starter test -count=1 -run '^TestStarterFlintCLI' .
	cd ui && node --test tools/api-contract.test.ts
	python3 -B scripts/docs-ui.py --browser

docs-api:
	GO="$(GO)" node ui/tools/docs-reference.mjs --write

docs-check-api:
	GO="$(GO)" node ui/tools/docs-reference.mjs

.PHONY: check-api test-api-grid test-api-consumers
check-api:
	GO="$(GO)" node ui/tools/check-api.mjs

test-api-grid:
	node ui/tools/check-api.mjs --grid

test-api-consumers:
	node ui/tools/check-api.mjs --consumers

.PHONY: test-upgrade test-upgrade-matrix test-integrations test-real-media rehearse-rc test-import-restart release-check
test-upgrade:
	sh scripts/test-upgrade.sh

test-upgrade-matrix:
	sh scripts/test-upgrade.sh --matrix

test-real-media: starter-assets
	GO="$(GO)" python3 -B scripts/real_media.py

test-integrations:
	GO="$(GO)" python3 -B scripts/test-integrations.py

rehearse-rc:
	GO="$(GO)" python3 -B scripts/test-integrations.py --rehearse-rc $(if $(FLINT_CANDIDATE_RC),--candidate-rc $(FLINT_CANDIDATE_RC))

test-import-restart:
	$(GO) test -count=1 -v -run '^TestBackgroundImportWorkerRestart$$' ./e2etest

release-check:
	GO="$(GO)" NPM="$(NPM)" GOLANGCI_LINT="$(GOLANGCI_LINT_CMD)" python3 -B scripts/release_check.py $(if $(FLINT_CANDIDATE_RC),--candidate-rc $(FLINT_CANDIDATE_RC))

.PHONY: test-sso
test-sso:
	sh examples/starter/web/test-sso.sh

.PHONY: test-first-login test-sqlite-quickstart test-generated-components docs-test-install
docs-test-install:
	GO="$(GO)" NPM="$(NPM)" python3 -B scripts/test-first-login.py --docs

test-first-login:
	GO="$(GO)" NPM="$(NPM)" python3 -B scripts/test-first-login.py

test-sqlite-quickstart:
	GO="$(GO)" python3 -B scripts/test-sqlite-quickstart.py

test-generated-components:
	$(GO) test -count=1 -v -run '^TestGeneratedComponentsWithBundledSDK$$' ./internal/commands
	FLINT_TEST_GENERATED_COMPONENTS=1 $(GO) test -count=1 -v -run '^TestGeneratedComponentPolicies$$' .

.PHONY: coverage-root coverage-all check-go-sql-fixtures
coverage-root:
	GO="$(GO)" python3 scripts/coverage.py root

coverage-all: check-go-sql-fixtures
	GO="$(GO)" python3 scripts/coverage.py all

# Require separate disposable SQL fixtures; the ordinary Go suite skips these when unset.
check-go-sql-fixtures: check-datagrid-sql-fixtures
	@missing=0; \
	  for engine in POSTGRES MYSQL; do \
	    for prefix in FLINT_TEST FLINT_TEST_ADMIN FLINT_TEST_DORMANT \
	      FLINT_TEST_PREFS FLINT_TEST_INBOX FLINT_TEST_OTP FLINT_TEST_RBAC FLINT_TEST_NOTIFYHUB FLINT_TEST_INVITE FLINT_TEST_INVITE_DUPLICATE \
	      FLINT_TEST_INVITE_WORKFLOW FLINT_TEST_WORKFLOW_MONITOR \
	      FLINT_TEST_ANALYTICS FLINT_TEST_QUEUE_MONITOR FLINT_TEST_QUEUE_CONTROL FLINT_TEST_RESOURCE FLINT_TEST_IMPORT FLINT_TEST_IMPORT_PANEL FLINT_TEST_BACKGROUND_IMPORT FLINT_TEST_OPERATIONS \
	      FLINT_TEST_MCP FLINT_TEST_MCP_QUEUE FLINT_TEST_MCP_PROPOSALS FLINT_TEST_MCP_REMOTE FLINT_TEST_MCP_REMOTE_PROPOSALS \
	      FLINT_TEST_MCP_MIXED_PROPOSALS FLINT_TEST_MCP_READ_ONLY_STDIO \
	      FLINT_TEST_WORKSPACE FLINT_TEST_RICHTEXT FLINT_TEST_FILE_UPLOAD FLINT_TEST_RELATIONS_TAGS; do \
	      var="$${prefix}_$${engine}_URL"; \
	      if [ -z "$$(printenv "$$var")" ]; then printf 'Set %s to a disposable test database.\n' "$$var" >&2; missing=1; fi; \
	    done; \
	  done; \
	  test "$$missing" -eq 0

test-integration-db: check-go-sql-fixtures
	GO="$(GO)" python3 -B scripts/go_modules.py test-integration-db

# Keep the DataGrid-specific fixtures separate from the base SQL suite list.
.PHONY: check-datagrid-sql-fixtures
check-datagrid-sql-fixtures:
	@missing=0; \
	  for engine in POSTGRES MYSQL; do \
	    for prefix in FLINT_TEST_GRID FLINT_TEST_DIRECTORY; do \
	      var="$${prefix}_$${engine}_URL"; \
	      if [ -z "$$(printenv "$$var")" ]; then printf 'Set %s to a disposable test database.\n' "$$var" >&2; missing=1; fi; \
	    done; \
	  done; \
	  test "$$missing" -eq 0

test-realtime:
	cd examples/starter && sh web/test-realtime-pilot.sh

test-echo:
	cd examples/starter && sh web/test-echo-integration.sh "$(GOWEBSOCKET)"

test-notifications:
	$(BROWSER_NOTIFICATIONS)

# The transport adapter is tested separately from the full starter.
test-starter-uploads:
	@test -n "$${FLINT_PLAYWRIGHT_PACKAGE:-}" || { printf '%s\n' 'Set FLINT_PLAYWRIGHT_PACKAGE to Playwright index.mjs.' >&2; exit 1; }
	cd integrations/gouploads && $(GO) test -count=1 -v -run '^TestBrowserResumesLaravelUploads$$' .

test-starter-video:
	@test -n "$${FLINT_PLAYWRIGHT_PACKAGE:-}" || { printf '%s\n' 'Set FLINT_PLAYWRIGHT_PACKAGE to Playwright index.mjs.' >&2; exit 1; }
	$(MAKE) starter-assets
	cd examples/starter && $(GO) test -race -count=1 -v .

.PHONY: test-panel-request test-components test-accessibility
test-accessibility:
	@set -eu; \
	  if [ "$${FLINT_TEST_SERIAL:-0}" = 1 ]; then \
	    FLINT_UX_ACCESSIBILITY=1 FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 FLINT_UX_WIDTHS=390,1280 FLINT_UX_STATES=0 node ui/tools/ux-matrix.mjs; \
	    FLINT_UX_ACCESSIBILITY=1 FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 FLINT_UX_WIDTHS=390,1280 FLINT_UX_STATES=1 node ui/tools/ux-matrix.mjs; \
	  else \
	    tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/flint-a11y.XXXXXXXX"); \
	    trap 'rm -rf "$$tmp"' EXIT; \
	    FLINT_UX_ACCESSIBILITY=1 FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 FLINT_UX_WIDTHS=390,1280 FLINT_UX_STATES=0 node ui/tools/ux-matrix.mjs >"$$tmp/pages.log" 2>&1 & p1=$$!; \
	    FLINT_UX_ACCESSIBILITY=1 FLINT_UX_STRICT=1 FLINT_UX_PARITY=1 FLINT_UX_WIDTHS=390,1280 FLINT_UX_STATES=1 node ui/tools/ux-matrix.mjs >"$$tmp/states.log" 2>&1 & p2=$$!; \
	    rc=0; wait "$$p1" || rc=1; wait "$$p2" || rc=1; \
	    cat "$$tmp/pages.log"; cat "$$tmp/states.log"; exit "$$rc"; \
	  fi

test-components:
	NPM="$(NPM)" python3 -B scripts/docs-ui.py --components

test-panel-request:
	node ui/tools/test-panel-request.mjs

test-datagrid:
	node ui/tools/test-datagrid-browser.mjs

test-dokploy-mcp:
	python3 examples/starter/test-dokploy-mcp.py

.PHONY: test-backoffice
test-backoffice:
	sh scripts/test-backoffice.sh

.PHONY: test-clean-consumer test-packaged-ui test-upload-consumer
test-consumer: test-backoffice
	$(MAKE) test-clean-consumer
	$(MAKE) test-packaged-ui
	$(MAKE) test-upload-consumer

test-clean-consumer:
	cd examples/starter && sh web/test-clean-consumer.sh

test-packaged-ui:
	cd examples/starter && sh web/test-clean-consumer.sh ui-features

test-upload-consumer:
	sh examples/starter/web/test-upload-consumer.sh

.PHONY: test-extensions
test-extensions:
	cd examples/starter && sh web/test-clean-consumer.sh extensions

# Both halves use bounded parallelism. FLINT_TEST_SERIAL=1 runs them in order.
.PHONY: check-fast check-fast-go check-fast-ui
check-fast:
	@GO="$(GO)" NPM="$(NPM)" python3 -B scripts/check_fast.py

check-fast-go:
	@GO="$(GO)" python3 -B scripts/check_fast.py go

check-fast-ui:
	@NPM="$(NPM)" python3 -B scripts/check_fast.py ui

check: ui-build
	$(MAKE) check-common

# The runner checks all SQL fixtures before starting writers. Each stage
# invokes one recipe with its own log, ports and Playwright output directory.
.PHONY: check-all-docker
check-all:
	@python3 -B scripts/check_all.py --sql

check-all-docker:
	@python3 -B scripts/check_all.py --sql --docker

check-common:
	@python3 -B scripts/check_all.py

.PHONY: check-runners check-starter check-scripts
check-scripts:
	python3 -B scripts/test_runners.py
	python3 -B scripts/test_fast_go.py
	python3 -B scripts/test_check_fast.py
	python3 -B scripts/test_release_check.py
	python3 -B scripts/test_release_modules.py
	python3 -B scripts/test_real_media.py
	python3 -B scripts/test_local_release.py
	python3 -B scripts/test_verify_release.py

check-runners: check-scripts
	python3 -B scripts/test_flint_assets.py
	GO="$(GO)" python3 -B scripts/test-fast.py --boundary-only

check-starter:
	@set -eu; \
	  : "$${FLINT_CHECK_DIR:?run via check-all or check-common}"; \
	  unset FLINT_TEST_STARTER_BIN FLINT_TEST_BROWSER_ASSETS_READY; \
	  if [ "$${FLINT_CHECK_WEB_BUILT:-}" = 1 ] && [ -n "$${FLINT_CHECK_SHARE:-}" ]; then export FLINT_TEST_BROWSER_ASSETS_READY=1; fi; \
	  fixture="$$FLINT_CHECK_DIR"; $(BUILD_BROWSER)

BROWSER_EDITOR = $(BROWSER_ENV) FLINT_TEST_PROFILE_EDITOR=1 $(NPM) --prefix examples/starter/web run test:browser
BROWSER_EDITOR_ACCOUNTS = FLINT_TEST_PROFILE_EDITOR=1 $(BROWSER_ACCOUNTS)
BROWSER_SECTIONS = GO="$(GO)" NPM="$(NPM)" sh scripts/test-sql-matrix.sh --engines sqlite sections
BROWSER_VIDEO = FLINT_STARTER_VIDEO_BINARY="$$FLINT_TEST_STARTER_BIN" FLINT_PLAYWRIGHT_PACKAGE="$$PWD/examples/starter/web/node_modules/playwright/index.mjs" \
	$(GO) -C examples/starter test -race -count=1 -v -run '^TestVideo(RuntimeFlagOnSharedBinary|AcrossProcessRestart)$$' .

.PHONY: force-check-profile
force-check-profile:

check-browser-%: force-check-profile
	@set -eu; $(or $(BROWSER_$*),$(error Unknown browser profile $*))
