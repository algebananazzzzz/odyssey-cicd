output "role" {
  description = "Object representing the created `aws_iam_role` resource."
  value = {
    arn       = aws_iam_role.role.arn
    id        = aws_iam_role.role.id
    name      = aws_iam_role.role.name
    unique_id = aws_iam_role.role.unique_id
  }
}

output "custom_policy" {
  description = "Object representing the created custom `aws_iam_policy` resource. Returns null if `custom_policy` is not set."
  value       = local.create_custom_policy ? aws_iam_policy.custom[0] : null
}

output "json" {
  description = "String representing the `json` document of the policy specified for the created custom `aws_iam_policy` resource. Returns null if `custom_policy` is not set."
  value       = local.create_custom_policy ? data.aws_iam_policy_document.custom[0].json : null
}
