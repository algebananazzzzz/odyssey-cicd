locals {
  scheduled = var.schedule_expression != ""
}

resource "aws_scheduler_schedule_group" "this" {
  count = local.scheduled ? 1 : 0
  name  = "${var.env}-app-schedulegrp-${var.project_code}"
}

resource "aws_scheduler_schedule" "this" {
  count      = local.scheduled ? 1 : 0
  name       = "${var.env}-app-schedule-${var.project_code}"
  group_name = aws_scheduler_schedule_group.this[0].name

  flexible_time_window {
    mode = "OFF"
  }

  schedule_expression          = var.schedule_expression
  schedule_expression_timezone = var.schedule_timezone

  target {
    arn      = module.lambda_function.function.arn
    role_arn = module.scheduler_role[0].role.arn

    retry_policy {
      maximum_event_age_in_seconds = 300
      maximum_retry_attempts       = 3
    }
  }
}

module "scheduler_role" {
  count  = local.scheduled ? 1 : 0
  source = "./modules/iam_role"
  name   = "${var.env}-app-iamrole-${var.project_code}-scheduler"
  assume_role_allowed_principals = [{
    type        = "Service"
    identifiers = ["scheduler.amazonaws.com"]
  }]
  custom_policy = {
    name = "${var.env}-app-iampolicy-${var.project_code}-scheduler"
    statements = {
      InvokeFunction = {
        effect    = "Allow"
        actions   = ["lambda:InvokeFunction"]
        resources = [module.lambda_function.function.arn]
      }
    }
  }
}
