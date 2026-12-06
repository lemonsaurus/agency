.PHONY: build tmux test-tmux install-tmux install install-claudejail install-claudejail-mac uninstall run clean test lint pane-guard

BINARY := agency
INSTALL_DIR := $(HOME)/.local/bin
GO := $(shell which go 2>/dev/null || echo $(HOME)/.pi/agent/bin/go)

build:
	mkdir -p bin
	$(GO) build -o bin/$(BINARY) ./cmd/agency

# Agency panes cannot write ~/.local/bin: installing is Lemon's.
pane-guard:
	@if grep -qs '^agency-pane' /proc/self/attr/current; then \
		echo "Installing agency is Lemon's: Agency panes cannot write ~/.local/bin or restart agency.service."; \
		echo "Send your controller this for Lemon to run in a plain ssh shell on the box:"; \
		echo "  cd $(CURDIR) && git log --oneline -5 && make install && systemctl --user restart agency.service"; \
		exit 1; \
	fi

# Agency's tmux: upstream plus tmux/patches, built with -g -O2 and archived by build-id.
tmux:
	tmux/build.sh

test-tmux: tmux
	tmux/tests/curw.sh build/tmux/tmux

install-tmux: pane-guard tmux
	mkdir -p $(INSTALL_DIR)
	cp build/tmux/tmux $(INSTALL_DIR)/tmux.new
	mv $(INSTALL_DIR)/tmux.new $(INSTALL_DIR)/tmux
	@echo "Installed $$($(INSTALL_DIR)/tmux -V) to $(INSTALL_DIR)/tmux. The running server keeps the old binary until agency restart-tmux."

install: pane-guard build
	mkdir -p $(INSTALL_DIR)
	cp bin/$(BINARY) $(INSTALL_DIR)/$(BINARY).new
	mv $(INSTALL_DIR)/$(BINARY).new $(INSTALL_DIR)/$(BINARY)
	cp scripts/agency-spawn $(INSTALL_DIR)/
	chmod +x $(INSTALL_DIR)/agency-spawn
	@echo "Installed to $(INSTALL_DIR)/agency and $(INSTALL_DIR)/agency-spawn"

install-claudejail: pane-guard
	mkdir -p $(INSTALL_DIR)
	cp scripts/claudejail $(INSTALL_DIR)/
	chmod +x $(INSTALL_DIR)/claudejail
	@echo "Installed claudejail to $(INSTALL_DIR)/claudejail"

install-claudejail-mac: pane-guard
	mkdir -p $(INSTALL_DIR)
	cp scripts/claudejail-mac $(INSTALL_DIR)/
	chmod +x $(INSTALL_DIR)/claudejail-mac
	@echo "Installed claudejail-mac to $(INSTALL_DIR)/claudejail-mac"
	@echo "First run will build the Docker image automatically (~1 min)"

uninstall: pane-guard
	rm -f $(INSTALL_DIR)/agency
	rm -f $(INSTALL_DIR)/agency-spawn
	rm -f $(INSTALL_DIR)/claudejail
	rm -f $(INSTALL_DIR)/claudejail-mac
	@echo "Uninstalled agency from $(INSTALL_DIR)"

run: build
	./bin/$(BINARY)

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

clean:
	rm -rf bin/
