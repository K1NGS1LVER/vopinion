BIN := bin/vopinion

.PHONY: build fmt vet test test-unit test-integration test-e2e test-docker generate clean docker-build docker-up docker-down

build:
	go build -o $(BIN) ./cmd/vopinion

generate:
	go run github.com/a-h/templ/cmd/templ@v0.3.1118 generate ./internal/web

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

test: test-unit test-integration test-eval test-e2e

test-unit:
	go test ./cmd/... ./internal/domain/... ./internal/store/... ./internal/embed/... ./internal/sim/... ./internal/eval/... ./internal/tui/... ./internal/web/... ./internal/mcp/... ./internal/media/... ./internal/server/...

test-integration:
	go test ./internal/api/... ./internal/llm/...

test-eval:
	rm -f data/eval-test.db*
	go run ./cmd/vopinion eval --scripted --ticks 20 --db data/eval-test.db

test-e2e:
	./scripts/e2e.sh

eval:
	go run ./cmd/vopinion eval --ticks 20

eval-local:
	go run ./cmd/vopinion eval --local --ticks 12

clean:
	rm -rf bin data

docker-build:
	docker build -t vopinion:local .

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

test-docker:
	./scripts/docker-smoke.sh
