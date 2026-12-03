locals {
  custom_domain = var.custom_domain != ""
}

data "aws_route53_zone" "this" {
  count = local.custom_domain ? 1 : 0
  name  = var.zone_name
}

resource "aws_acm_certificate" "api" {
  count             = local.custom_domain ? 1 : 0
  domain_name       = var.custom_domain
  validation_method = "DNS"

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_route53_record" "api_validation" {
  for_each = local.custom_domain ? {
    for o in aws_acm_certificate.api[0].domain_validation_options : o.domain_name => o
  } : {}

  zone_id         = data.aws_route53_zone.this[0].zone_id
  name            = each.value.resource_record_name
  type            = each.value.resource_record_type
  records         = [each.value.resource_record_value]
  ttl             = 60
  allow_overwrite = true
}

resource "aws_acm_certificate_validation" "api" {
  count                   = local.custom_domain ? 1 : 0
  certificate_arn         = aws_acm_certificate.api[0].arn
  validation_record_fqdns = [for r in aws_route53_record.api_validation : r.fqdn]
}

module "api_domain" {
  count                    = local.custom_domain ? 1 : 0
  source                   = "./modules/apigw_domain_integration"
  domain_name              = var.custom_domain
  zone_id                  = data.aws_route53_zone.this[0].zone_id
  regional_certificate_arn = aws_acm_certificate_validation.api[0].certificate_arn
  apigw_api_id             = module.api.api.id
  apigw_stage_id           = module.api.stage.id
}
