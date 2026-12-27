.DEFAULT_GOAL := help
.PHONY: build install system uninstall sync-themes format format-check tidy-check lint test bench test-go test-py test-system-setup test-dotfiles test-bin test-theme test-ide-fleet test-env test-zsh test-completions test-vim test-fonts check clean help

## build: Compile native Go CLI binaries into .build/ (zero external dependencies).
build:
	@mkdir -p .build && env -u GOROOT go build -trimpath -o .build/ide ./cmd/ide && printf 'plain\n' > .build/.ide.mode

## install: Install dotfiles, bin utilities, fonts, plugins, and user tools (user-space, no sudo).
install:
	@./setup.sh --user

## system: Full machine provisioning with native OS packages (requires sudo).
system:
	@./setup.sh

## uninstall: Uninstall all managed dotfiles, fonts, and user tools.
uninstall:
	@./setup.sh --uninstall

## sync-themes: Synchronize derived bat, btop, Ghostty, standalone Vim and Bash, and doc catalog files from colors/themes/*.theme.
sync-themes:
	@./bin/theme --sync-assets

## format: Format all Go source files under cmd/ and internal/ with gofmt -s.
format:
	@gofmt -s -w cmd internal

## format-check: Verify Go source files under cmd/ and internal/ are formatted cleanly.
format-check:
	@unformatted="$$(gofmt -s -l cmd internal)"; \
	if [ -n "$$unformatted" ]; then \
		echo "The following Go files are not formatted with 'gofmt -s':"; \
		printf '%s\n' "$$unformatted"; \
		echo "Run 'make format' locally."; \
		exit 1; \
	fi

## tidy-check: Verify go.mod is valid, zero-dependency, and clean with zero diff.
tidy-check:
	@env -u GOROOT go mod verify
	@env -u GOROOT go mod tidy
	@git diff --exit-code -- go.mod
	@if [ -f go.sum ]; then echo "Error: unexpected go.sum (repo must remain zero third-party Go deps)" >&2; exit 1; fi

## lint: Run syntax validation, ShellCheck, Python AST/pyright, gofmt/go vet/revive, and documentation hygiene checks.
lint:
	@./tests/lint.sh

## test: Run all 12 unit and integration test suites in parallel.
test:
	@./tests/run.sh

## bench: Run Go performance benchmarks with allocation tracking.
bench:
	@env -u GOROOT go test -run='^$$' -bench=. -benchmem ./...

test-go test-py test-system-setup test-dotfiles test-bin test-theme test-ide-fleet test-env test-zsh test-completions test-vim test-fonts:
	@./tests/run.sh $(@:test-%=%)

## check: Run formatting, module hygiene, static analysis, path hygiene audit, and all 12 test suites.
check: format-check tidy-check lint test
	@if grep -rnE '(/home/|/Users/)[a-zA-Z0-9_-]+' cmd/ internal/ libexec/ setup/ bin/ dotfiles/ tests/ .agents/ .github/ | grep -vE '/home/user([^a-zA-Z0-9_-]|$$)'; then \
		echo "Error: Hardcoded personal home path detected above." >&2; \
		exit 1; \
	fi

## clean: Remove local build artifacts.
clean:
	@if [ -L "$$HOME/.local/bin/ide" ]; then \
		t="$$(readlink "$$HOME/.local/bin/ide" 2>/dev/null || true)"; \
		if [ "$$t" = "$$PWD/.build/ide" ]; then \
			ln -sfn "$$PWD/bin/ide" "$$HOME/.local/bin/ide"; \
		fi; \
	fi
	@rm -rf .build

## help: Show available make targets.
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## //'
