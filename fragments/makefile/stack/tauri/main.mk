CARGO_MANIFEST := --manifest-path src-tauri/Cargo.toml

setup: ## Install dependencies
	npm ci --prefer-offline --no-audit --no-fund
	if [ "$$(uname -s)" = Linux ]; then scripts/linux-deps.sh; fi

check: ## Format + lint
	cargo fmt $(CARGO_MANIFEST) --check
	cargo clippy $(CARGO_MANIFEST) -- -D warnings

test: ## Unit tests
	cargo test $(CARGO_MANIFEST)

build: ## Compile the app without packaging installers
	npx tauri build --no-bundle
