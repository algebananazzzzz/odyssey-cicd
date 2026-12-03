locals {
  custom_domain = var.custom_domain != ""
}

data "aws_route53_zone" "this" {
  count = local.custom_domain ? 1 : 0
  name  = var.zone_name
}

module "site" {
  source = "./modules/cloudfront_s3_origin"

  origin_bucket_name = "${var.env}-web-bucket-${var.project_code}"
  cloudfront_comment = "${var.env}-web-cdn-${var.project_code}"

  cloudfront_default_root_object = "index.html"
  cloudfront_function_associations = [{
    event_type   = "viewer-request"
    function_arn = aws_cloudfront_function.rewrite.arn
  }]

  cloudfront_aliases = local.custom_domain ? [var.custom_domain] : null
  cloudfront_viewer_certificate = local.custom_domain ? {
    acm_certificate_arn      = aws_acm_certificate_validation.site[0].certificate_arn
    minimum_protocol_version = "TLSv1.2_2021"
    ssl_support_method       = "sni-only"
  } : null
  route53_zone_id = local.custom_domain ? data.aws_route53_zone.this[0].zone_id : null
}

output "site_url" {
  description = "Where this environment's site is served."
  value       = "https://${module.site.domain_name}"
}
