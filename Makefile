# Hearth: run `make` to list the targets.

# The Pi to deploy to. Override per call: make deploy PI=me@192.168.1.50
PI          ?= pi@hearth.local
REMOTE_DIR  := /opt/hearth
SERVICE     := hearth
KIOSK       := hearth-kiosk

VERSION := $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help dev dev-fake web build build-pi test check release deploy install-pi logs clean

help: ## List the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-11s %s\n", $$1, $$2}'

web/node_modules/.installed: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

dev: web/node_modules/.installed ## Run the Go API and the Vite dev server; open http://localhost:5173
	@echo "Open http://localhost:5173  (Ctrl-C stops both)"
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/hearth & \
	(cd web && npm run dev -- --host) & \
	wait

dev-fake: web/node_modules/.installed ## Like dev, but with a pretend Google and its own database (data/fake.db)
	@echo "Open http://localhost:5173. Google client id: fake-client-id, secret: fake-client-secret"
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/fakegoogle & \
	HEARTH_DB=data/fake.db HEARTH_GOOGLE_FAKE=http://127.0.0.1:9999 go run ./cmd/hearth & \
	(cd web && npm run dev -- --host) & \
	wait

web: web/node_modules/.installed ## Build the React app into web/dist
	cd web && npm run build
	@touch web/dist/.gitkeep

build: web ## Build bin/hearth for this machine
	go build -ldflags "$(LDFLAGS)" -o bin/hearth ./cmd/hearth

build-pi: web ## Build bin/hearth-linux-arm64 for the Raspberry Pi
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/hearth-linux-arm64 ./cmd/hearth

test: ## Run the Go tests
	go test ./...

check: web/node_modules/.installed ## Everything that should pass before a commit
	gofmt -l . | (! grep .) || (echo "gofmt needed on the files above" && false)
	go vet ./...
	go test ./...
	cd web && npm run typecheck

# A release is what the Pi installs by itself (overnight, or Settings → Updates
# → Update now). It's built here, like everything else, and published on this
# repository's GitHub Releases page, which the Pi checks (it must be public).
# The tag is made first so the build's `git describe` version is exactly vX.Y.Z,
# hence the second `make` (VERSION above was worked out before the tag existed).
release: ## Publish a release the Pi will install: make release V=0.2.0
	@echo "$(V)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || (echo "Usage: make release V=0.2.0 (no leading v)" && false)
	@test -z "$$(git status --porcelain)" || (echo "Commit or stash your changes first: a release is exactly what's committed." && false)
	@git fetch -q origin main && test "$$(git rev-parse HEAD)" = "$$(git rev-parse origin/main)" \
		|| (echo "HEAD isn't origin/main. Push main (or check it out) first." && false)
	@! git rev-parse -q --verify "refs/tags/v$(V)" >/dev/null || (echo "v$(V) already exists." && false)
	@command -v gh >/dev/null || (echo "Needs the GitHub CLI: https://cli.github.com, then gh auth login" && false)
	$(MAKE) check
	git tag -a v$(V) -m "Hearth v$(V)"
	$(MAKE) build-pi || (git tag -d v$(V) && false)
	@go version -m bin/hearth-linux-arm64 | grep -q -- '-X main.version=v$(V)[ "]' \
		|| (git tag -d v$(V); echo "The build isn't stamped v$(V); tag removed." && false)
	rm -rf bin/release && mkdir -p bin/release && cp bin/hearth-linux-arm64 bin/release/
	cd bin/release && sha256sum hearth-linux-arm64 > SHA256SUMS
	git push origin v$(V)
	gh release create v$(V) bin/release/hearth-linux-arm64 bin/release/SHA256SUMS --title "Hearth v$(V)" --generate-notes
	@echo "Released v$(V). The Pi installs it tonight, or now from Settings → Updates."

deploy: build-pi ## Build for the Pi, copy it over and restart (the wall reloads itself)
	scp bin/hearth-linux-arm64 $(PI):/tmp/hearth
	ssh $(PI) 'sudo install -m 0755 /tmp/hearth $(REMOTE_DIR)/hearth && rm /tmp/hearth && sudo systemctl restart $(SERVICE)'
	@echo "Deployed $(VERSION) to $(PI)"

install-pi: ## One-time Pi setup: install the server and kiosk services (see deploy/PI-SETUP.md)
	ssh $(PI) 'sudo mkdir -p $(REMOTE_DIR) && mkdir -p ~/.config/systemd/user'
	scp deploy/$(SERVICE).service deploy/$(KIOSK).service $(PI):/tmp/
	ssh $(PI) 'sudo mv /tmp/$(SERVICE).service /etc/systemd/system/ \
		&& sudo systemctl daemon-reload && sudo systemctl enable $(SERVICE) \
		&& mv /tmp/$(KIOSK).service ~/.config/systemd/user/ \
		&& systemctl --user daemon-reload && systemctl --user enable $(KIOSK)'
	@echo "Services installed. Now run: make deploy PI=$(PI), then reboot the Pi."

logs: ## Follow the server's log on the Pi
	ssh -t $(PI) 'journalctl -u $(SERVICE) -f'

clean: ## Remove build output
	rm -rf bin web/dist/assets web/dist/index.html
