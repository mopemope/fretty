export GOWORK := off
export GOTOOLCHAIN := local

.PHONY: check build check-audio build-audio

check:
	@files=$$(gofmt -l .) || exit 1; if test -n "$$files"; then echo "$$files"; exit 1; fi
	go mod tidy -diff
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 go test -count=1 ./...
	CGO_ENABLED=0 go build -mod=readonly ./...

build:
	CGO_ENABLED=0 go build -mod=readonly -o ./bin/fretty ./cmd/fretty

check-audio: check
	CGO_ENABLED=1 go vet ./...
	CGO_ENABLED=1 go test -race -count=1 ./...
	CGO_ENABLED=1 go build -mod=readonly ./...

build-audio:
	CGO_ENABLED=1 go build -mod=readonly -o ./bin/fretty ./cmd/fretty
