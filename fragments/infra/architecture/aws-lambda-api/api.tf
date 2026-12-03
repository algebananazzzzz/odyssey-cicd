module "api" {
  source = "./modules/apigw"
  name   = "${var.env}-api-apigw-${var.project_code}"
}

module "api_lambda_integration" {
  source                    = "./modules/apigw_lambda_integration"
  function_name             = module.lambda_function.function.function_name
  function_invoke_arn       = module.lambda_function.function.invoke_arn
  api_gateway_id            = module.api.api.id
  api_gateway_execution_arn = module.api.api.execution_arn
}

# The integration module routes ANY /{proxy+}, which does not match the bare
# root path.
resource "aws_apigatewayv2_route" "root" {
  api_id    = module.api.api.id
  route_key = "ANY /"
  target    = "integrations/${module.api_lambda_integration.integration.id}"
}

output "api_endpoint" {
  description = "Invoke URL of the API's default stage."
  value       = module.api.stage.invoke_url
}
