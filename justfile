default:
    @just --list

test:
    go test ./...

test-race:
    go test -race -shuffle=on ./...

cover:
    go test -coverprofile=coverage.out ./...
    go tool cover -html=coverage.out

bench:
    go test -run=^$ -bench=. -benchmem ./...

fuzz:
    go test -run=^$ -fuzz=FuzzFromBytes -fuzztime=10s

fuzz-md:
    go test -run=^$ -fuzz=FuzzMarkdown -fuzztime=10s

fmt:
    gofmt -w *.go

fmt-check:
    test -z "$(gofmt -l *.go)"

vet:
    go vet ./...

lint:
    golangci-lint run

vuln:
    govulncheck ./...

tidy:
    go mod tidy

check: fmt-check vet test test-race lint vuln
