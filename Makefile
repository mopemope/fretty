export GOWORK := off
export GOTOOLCHAIN := local

.PHONY: check build check-audio build-audio demo demo-guitar demo-silent

check:
	@files=$$(gofmt -l .) || exit 1; if test -n "$$files"; then echo "$$files"; exit 1; fi
	go mod tidy -diff
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 go test -count=1 ./...
	CGO_ENABLED=0 go build -mod=readonly ./...

demo:
	CGO_ENABLED=1 go run -mod=readonly ./cmd/fretty tui --file config.local.json --preset presets/demo-riff.json --riff

demo-guitar:
	CGO_ENABLED=1 go run -mod=readonly ./cmd/fretty tui --file config.local.json --preset presets/demo.json --block-frames 128

demo-silent:
	CGO_ENABLED=0 go run -mod=readonly ./cmd/fretty tui --demo

build:
	CGO_ENABLED=0 go build -mod=readonly -o ./bin/fretty ./cmd/fretty

check-audio: check
	CGO_ENABLED=1 go vet ./...
	CGO_ENABLED=1 go test -race -count=1 ./...
	CGO_ENABLED=1 go build -mod=readonly ./...

build-audio:
	CGO_ENABLED=1 go build -mod=readonly -o ./bin/fretty ./cmd/fretty

.PHONY: check-nam-core
check-nam-core:
	@test -n "$(NAM_RENDER)" && test -n "$(NAM_CORE)" || { echo "Set NAM_RENDER and NAM_CORE to absolute paths" >&2; exit 1; }
	CGO_ENABLED=0 go test -count=1 -v ./internal/nam -args -render "$(NAM_RENDER)" -example "$(NAM_CORE)/example_models/wavenet.nam"

.PHONY: check-nam-rig
check-nam-rig:
	@test -n "$(NAM_RENDER)" && test -n "$(NAM_RIG)" || { echo "Set NAM_RENDER and NAM_RIG to absolute paths" >&2; exit 1; }
	CGO_ENABLED=0 go test -count=1 -v ./internal/nam -run '^TestFullRig$$' -args -render "$(NAM_RENDER)" -rig "$(NAM_RIG)"
