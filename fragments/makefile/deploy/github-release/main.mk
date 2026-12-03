deploy: ## Release to ENV
	ENV=$(ENV) scripts/release-tauri.sh
