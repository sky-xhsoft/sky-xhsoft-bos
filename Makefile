SHELL := /bin/bash
# Environment and command-line settings take precedence over local defaults.
XHSKY_ENV_KEYS := DATABASE_URL TEST_DATABASE_URL E2E_DATABASE_URL XHSKY_ADDR XHSKY_ORIGIN XHSKY_WORKERS XHSKY_WORKER_TAG API_PORT WEB_PORT VERIFY_DIR
$(foreach key,$(XHSKY_ENV_KEYS),$(if $(filter environment,$(origin $(key))),$(eval override $(key) := $($(key)))))
# Capture the unexpanded password. Neither the environment nor .env values
# should be interpreted as Make syntax when exported to a recipe.
ifneq ($(filter environment command line,$(origin XHSKY_ADMIN_PASSWORD)),)
override XHSKY_ADMIN_PASSWORD := $(value XHSKY_ADMIN_PASSWORD)
endif
-include .env
override XHSKY_ADMIN_PASSWORD := $(value XHSKY_ADMIN_PASSWORD)
API_PORT ?= $(or $(lastword $(subst :, ,$(XHSKY_ADDR))),8090)
WEB_PORT ?= 5180
override XHSKY_ADDR := 127.0.0.1:$(API_PORT)
XHSKY_ORIGIN ?= http://127.0.0.1:$(WEB_PORT)
export
GOPATH ?= /tmp/xh-sky-go
GOMODCACHE ?= /tmp/xh-sky-gomod
GOCACHE ?= /tmp/xh-sky-gocache
VERIFY_DIR ?= /home/work/sky-work/verify-next
.PHONY: install db api worker web lint test test-web e2e ci build api-e2e worker-e2e web-e2e

db:
	cd server && go run ./cmd/xh-sky migrate
install:
	cd server && go run ./cmd/xh-sky install
api:
	cd server && go run ./cmd/xh-sky api
worker:
	cd server && go run ./cmd/xh-sky worker
web:
	cd web && npm run dev
# Built front end (P1): run `make build` first; serves web/dist with gzip and proxies /api.
serve-web:
	cd server && ../bin/xh-sky web
build:
	mkdir -p bin
	cd server && go build -o ../bin/xh-sky ./cmd/xh-sky
	cd web && npm run build
lint:
	python3 scripts/check_go_lines.py
	cd server && test -z "$$(gofmt -l cmd internal)" && go vet ./...
	cd web && npm run lint

test:
	# One fresh database per package (xhsky_test_<pkg>), GO_TEST_JOBS packages in parallel.
	bash scripts/go-test.sh
test-web:
	cd web && npm test

# E2E needs the test-only fixtures (xhsky_testfixtures); production `make build` never links them.
# It builds bin/xh-sky-e2e and never touches bin/xh-sky or web/dist; the vite build check
# writes to bin/web-e2e-check.
XHSKY_BIN ?= $(CURDIR)/bin/xh-sky-e2e
e2e:
	mkdir -p bin
	cd server && go build -tags=xhsky_testfixtures -o $(XHSKY_BIN) ./cmd/xh-sky
	cd web && npx vue-tsc --noEmit && npx vite build --outDir ../bin/web-e2e-check --logLevel warn
	bash scripts/e2e.sh
api-e2e:
	cd server && DATABASE_URL="$$E2E_DATABASE_URL" $(XHSKY_BIN) api
worker-e2e:
	cd server && DATABASE_URL="$$E2E_DATABASE_URL" $(XHSKY_BIN) worker
web-e2e:
	cd web && npm run dev
ci: lint test test-web e2e
