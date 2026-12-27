export GOWORK := off
export GOTOOLCHAIN := local

.PHONY: check check-skills build check-audio build-audio demo demo-riff demo-guitar demo-silent

check: check-skills
	@files=$$(gofmt -l .) || exit 1; if test -n "$$files"; then echo "$$files"; exit 1; fi
	go mod tidy -diff
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 go test -count=1 ./...
	CGO_ENABLED=0 go build -mod=readonly ./...

check-skills:
	CGO_ENABLED=0 go run ./internal/checkskills

demo: demo-silent

DEMO_FILES := config.local.json models.local/jcm800-sc20.nam
MISSING_DEMO_FILES := $(filter-out $(wildcard $(DEMO_FILES)),$(DEMO_FILES))

.PHONY: check-demo-files
check-demo-files:
	@for file in $(DEMO_FILES); do \
		test -f "$$file" && test -r "$$file" || { echo "Missing or unreadable $$file. See README for setup." >&2; exit 1; }; \
	done

demo-riff: check-demo-files
	CGO_ENABLED=1 go run -mod=readonly ./cmd/fretty tui --file config.local.json --preset ./presets/demo-riff.json --riff

ifeq ($(MISSING_DEMO_FILES),)
demo-guitar: check-demo-files
	CGO_ENABLED=1 go run -mod=readonly ./cmd/fretty tui --file config.local.json --preset ./presets/demo.json --block-frames 128
else
demo-guitar:
	@echo 'Starting silent demo. Missing $(MISSING_DEMO_FILES). See README for guitar setup.' >&2
	@$(MAKE) --no-print-directory demo-silent
endif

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


# Device setup and playback are explicit later steps.
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DESTDIR ?=
FRETTY ?= $(BINDIR)/fretty
export BINDIR DESTDIR FRETTY

TONE_COMMANDS := tone-search tone-plan tone-fx tone-evaluate tone-refine tone-shape tone-history tone-feedback tone-compare tone-similar tone-match
.PHONY: install install-go install-offline $(TONE_COMMANDS) tone-mcp
install-go: private override export CGO_ENABLED = 1
install-offline: private override export CGO_ENABLED = 0
install install-go install-offline:
	@test "$$(go env GOOS)" = linux || { echo 'Installation requires a Linux build target.' >&2; exit 1; }
	@set -eu; \
		dir="$${DESTDIR}$$BINDIR"; \
		case "$$BINDIR" in /*) ;; *) echo 'BINDIR must be absolute.' >&2; exit 1;; esac; \
		case "$$DESTDIR" in ""|/*) ;; *) echo 'DESTDIR must be empty or absolute.' >&2; exit 1;; esac; \
		build=$$(mktemp -d); stage=; \
		trap 'rm -rf -- "$$build"; if test -n "$$stage"; then rm -f -- "$$stage"; fi' EXIT; \
		trap 'exit 1' HUP INT TERM; \
		go build -mod=readonly $(if $(filter install,$@),-tags a2simd) -o "$$build/fretty" ./cmd/fretty; \
		mkdir -p -- "$$dir"; \
		if test "$@" = install; then \
			for file in LICENSE NOTICE; do \
				stage=$$(mktemp -- "$$dir/.fretty.XXXXXX"); \
				install -m 0644 -- "$(NAM_A2)/$$file" "$$stage"; \
				mv -fT -- "$$stage" "$$dir/fretty.$$file"; \
			done; \
		fi; \
		stage=$$(mktemp -- "$$dir/.fretty.XXXXXX"); \
		install -m 0755 -- "$$build/fretty" "$$stage"; \
		mv -fT -- "$$stage" "$$dir/fretty"; \
		printf 'Installed %s\n' "$$dir/fretty"

# Preserve stdin and keep stdout reserved for JSON / MCP, including make -C.
ifneq ($(filter $(TONE_COMMANDS) tone-mcp,$(MAKECMDGOALS)),)
MAKEFLAGS += --no-print-directory
endif
$(TONE_COMMANDS):
	@"$$FRETTY" tone $(@:tone-%=%) --json

tone-mcp:
	@"$$FRETTY" mcp --stdio

.PHONY: check-nam-core
check-nam-core:
	@test -n "$(NAM_RENDER)" && test -n "$(NAM_CORE)" || { echo "Set NAM_RENDER and NAM_CORE to absolute paths" >&2; exit 1; }
	CGO_ENABLED=0 go test -count=1 -v ./internal/nam -args -render "$(NAM_RENDER)" -example "$(NAM_CORE)/example_models/wavenet.nam"

.PHONY: check-nam-rig
check-nam-rig:
	@test -n "$(NAM_RENDER)" && test -n "$(NAM_RIG)" || { echo "Set NAM_RENDER and NAM_RIG to absolute paths" >&2; exit 1; }
	CGO_ENABLED=0 go test -count=1 -v ./internal/nam -run '^TestFullRig$$' -args -render "$(NAM_RENDER)" -rig "$(NAM_RIG)"

NAM_A2 ?= $(CURDIR)/third_party/nam-a2-engine

.PHONY: bench-a2 check-a2 build-a2 verify-a2
install bench-a2 check-a2 build-a2: verify-a2
install bench-a2 check-a2 build-a2: override export CGO_ENABLED = 1
install bench-a2 check-a2 build-a2: override export CGO_CPPFLAGS = -I "$(NAM_A2)/engines/simd"
verify-a2:
	@test "$$(go env GOOS)" = linux && test "$$(go env CGO_ENABLED)" = 1 || { echo "A2 requires Linux and CGO_ENABLED=1"; exit 1; }
	@case "$(NAM_A2)" in /*) ;; *) echo "Set NAM_A2 to the absolute path of the pinned nam-a2-engine directory"; exit 1;; esac
	@test -f "$(NAM_A2)/engines/simd/a2lite/nam_a2lite.h" || { echo "A2 engine missing. See docs/bench.md for submodule setup or set NAM_A2 to an absolute path." >&2; exit 1; }
	cd "$(NAM_A2)" && sha256sum -c "$(CURDIR)/internal/nam/testdata/a2-simd.sha256"

bench-a2:
	go test -tags a2bench -run '^TestA2$$' -count=1 -v ./internal/nam
	go test -tags a2bench -run '^$$' -bench '^BenchmarkA2$$' -benchmem -benchtime=1000x -count=3 ./internal/nam

check-a2:
	@set -eu; root=$$(mktemp -d); trap 'rm -rf -- "$$root"' EXIT; \
		$(MAKE) install DESTDIR="$$root" BINDIR=/bin; \
		go version -m "$$root/bin/fretty" | grep -F -- '-tags=a2simd'; \
		"$$root/bin/fretty" version | grep -Fx 'NAM build: A2 SIMD'; \
		cmp "$(NAM_A2)/LICENSE" "$$root/bin/fretty.LICENSE"; \
		cmp "$(NAM_A2)/NOTICE" "$$root/bin/fretty.NOTICE"
	go vet -tags a2simd ./...
	go test -race -tags a2simd -count=1 ./...
	A2_EXPECT_SCALAR=1 CGO_CFLAGS="-DNAM_A2_SIMD_SCALAR" go test -tags a2simd -count=1 -run '^TestA2Dispatch$$' ./internal/nam

build-a2:
	go build -mod=readonly -tags a2simd -o ./bin/fretty-a2 ./cmd/fretty
	cp "$(NAM_A2)/LICENSE" ./bin/fretty-a2.LICENSE
	cp "$(NAM_A2)/NOTICE" ./bin/fretty-a2.NOTICE
