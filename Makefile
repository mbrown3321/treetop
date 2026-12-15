# Checks run by the commit hook (.claude/hooks/guard-git.sh) and CI.
.PHONY: check fmt fmt-check lint test build

check: fmt-check lint test build

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed (run make fmt):"; echo "$$out"; exit 1; fi

lint:
	go vet ./...

test:
	go test -race ./...

build:
	go build -o treetop .
