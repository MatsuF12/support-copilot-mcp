.PHONY: test vet fmt check build run
test:
	go test -race -count=1 ./...
vet:
	go vet ./...
fmt:
	gofmt -w .
check: vet test
build:
	go build -o bin/support-copilot-mcp ./cmd/support-copilot-mcp
run:
	go run ./cmd/support-copilot-mcp
