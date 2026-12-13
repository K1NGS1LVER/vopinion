BIN := bin/vopinion

.PHONY: build fmt vet test test-unit test-integration test-e2e clean

build:
	go build -o $(BIN) ./cmd/vopinion

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

test: test-unit test-integration test-e2e

test-unit:
	go test ./internal/domain/... ./internal/store/... ./internal/embed/... ./internal/sim/... ./internal/eval/... ./internal/tui/...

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
