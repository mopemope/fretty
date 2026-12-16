export GOWORK := off
export GOTOOLCHAIN := local

.PHONY: check build

check:
	@files=$$(gofmt -l .) || exit 1; if test -n "$$files"; then echo "$$files"; exit 1; fi
	go mod tidy -diff
	go vet ./...
	CGO_ENABLED=0 go test -count=1 ./...
	CGO_ENABLED=0 go build -mod=readonly ./...

build:
	CGO_ENABLED=0 go build -mod=readonly -o ./bin/fretty ./cmd/fretty
