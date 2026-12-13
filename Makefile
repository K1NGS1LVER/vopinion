BIN := bin/vopinion

.PHONY: build fmt vet test test-unit test-integration test-e2e generate clean

build:
	go build -o $(BIN) ./cmd/vopinion

generate:
	go run github.com/a-h/templ/cmd/templ@v0.3.1118 generate ./internal/web

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

test: test-unit test-integration test-e2e

test-unit:
	go test ./internal/domain/... ./internal/store/... ./internal/embed/... ./internal/sim/... ./internal/eval/... ./internal/tui/... ./internal/web/... ./internal/mcp/... ./internal/media/...

test-integration:
	go test ./internal/api/... ./internal/llm/...

test-e2e:
	./scripts/e2e.sh

eval:
	go run ./cmd/vopinion eval --ticks 20

eval-local:
	go run ./cmd/vopinion eval --local --ticks 12

clean:
	rm -rf bin data
