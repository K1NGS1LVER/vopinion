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
	go test ./internal/domain/... ./internal/store/... ./internal/embed/... ./internal/sim/...

test-integration:
	go test ./internal/api/... ./internal/llm/...

test-e2e:
	./scripts/e2e.sh

clean:
	rm -rf bin data
