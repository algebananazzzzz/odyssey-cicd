setup: ## Install dependencies
	npm ci --prefer-offline --no-audit --no-fund

check: ## Format + lint + types
	npx prettier --check .
	npx eslint .
	npx tsc --noEmit

test: ## Unit tests
	npx vitest run

build: ## Bundle the handler
	npm run build
