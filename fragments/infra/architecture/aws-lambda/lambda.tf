module "lambda_function" {
  source             = "./modules/lambda_function"
  function_name      = "${var.env}-app-func-${var.project_code}"
  execution_role_arn = module.execution_role.role.arn
  deployment_package = {
    image_uri = "${aws_ecr_repository.this.repository_url}:placeholder"
  }
  ignore_deployment_package_changes = true

  timeout     = var.lambda_timeout
  memory_size = var.lambda_memory_size

  depends_on = [terraform_data.placeholder_image]
}
