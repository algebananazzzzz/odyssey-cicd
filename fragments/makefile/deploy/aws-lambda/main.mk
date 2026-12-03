deploy: ## Deploy to ENV
	ENV=$(ENV) PROJECT={{PROJECT}} scripts/deploy-lambda.sh
