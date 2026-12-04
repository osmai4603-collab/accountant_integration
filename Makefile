.PHONY: build test test-race vet migrate-up docker-build docker-build-api docker-build-worker docker-build-admin docker-smoke

GO ?= go
DOCKER ?= docker
IMAGE_PREFIX ?= accountant-integration
IMAGE_TAG ?= latest

build:
	$(GO) build ./...

test:
	$(GO) test ./...

test-race:
	$(GO) test -race -p 1 -count=1 ./...

vet:
	$(GO) vet ./...

migrate-up:
	@if [ -z "$(strip $(INTEGRATION_DB_DSN))" ]; then \
		echo "INTEGRATION_DB_DSN is required" >&2; \
		exit 2; \
	fi
	@command -v psql >/dev/null 2>&1 || { echo "psql is required" >&2; exit 2; }
	@set -e; \
	for migration in migrations/*.up.sql; do \
		echo "Applying $$migration"; \
		psql "$(INTEGRATION_DB_DSN)" -v ON_ERROR_STOP=1 -f "$$migration"; \
	done

docker-build-api:
	$(DOCKER) build --build-arg SERVICE=api --target api -t $(IMAGE_PREFIX)/api:$(IMAGE_TAG) .

docker-build-worker:
	$(DOCKER) build --build-arg SERVICE=worker --target worker -t $(IMAGE_PREFIX)/worker:$(IMAGE_TAG) .

docker-build-admin:
	$(DOCKER) build --build-arg SERVICE=admin --target admin -t $(IMAGE_PREFIX)/admin:$(IMAGE_TAG) .

docker-build: docker-build-api docker-build-worker docker-build-admin

docker-smoke:
	@set -e; \
	for service in api worker admin; do \
		image="$(IMAGE_PREFIX)/$$service:$(IMAGE_TAG)"; \
		$(DOCKER) run --rm --entrypoint /bin/sh "$$image" -c \
			'test "$$(id -u)" = "65532" && test -r /app/service && test -f /etc/ssl/certs/ca-certificates.crt'; \
	done
