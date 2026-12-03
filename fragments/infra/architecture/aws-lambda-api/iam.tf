module "execution_role" {
  source = "./modules/iam_role"
  name   = "${var.env}-app-iamrole-${var.project_code}-lambda"
  policy_attachments = [
    "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole",
  ]
}
