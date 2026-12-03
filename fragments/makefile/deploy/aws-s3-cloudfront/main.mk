DIST ?= dist

deploy: ## Deploy to ENV
	ENV=$(ENV) PROJECT={{PROJECT}} DIST=$(DIST) scripts/deploy-s3.sh
