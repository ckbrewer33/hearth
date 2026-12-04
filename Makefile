# Hearth: run `make` to list the targets.

# The Pi to deploy to. Override per call: make deploy PI=me@192.168.1.50
PI          ?= pi@hearth.local
REMOTE_DIR  := /opt/hearth
SERVICE     := hearth
KIOSK       := hearth-kiosk

VERSION := $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help dev dev-fake web build build-pi test check deploy install-pi logs clean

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
