.PHONY: build test fmt vet checks

build:
	go build -o envtest-start main.go

test:
	go test ./pkg/...

fmt:
	gofmt -l .

vet:
	go vet ./...

checks:
	@test -z "$$(gofmt -l .)" || (echo "run 'gofmt -w .' to fix formatting"; exit 1)
	go vet ./...
	go test ./pkg/...
