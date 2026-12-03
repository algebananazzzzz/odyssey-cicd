variable "custom_domain" {
  description = "Hostname that serves this environment's site, e.g. www.example.com. Empty means only the cloudfront.net domain."
  type        = string

  validation {
    condition     = var.custom_domain == "" || var.zone_name != ""
    error_message = "custom_domain needs zone_name: the Route53 hosted zone it belongs to."
  }
}

variable "zone_name" {
  description = "Existing Route53 hosted zone that holds custom_domain, e.g. example.com."
  type        = string
}
