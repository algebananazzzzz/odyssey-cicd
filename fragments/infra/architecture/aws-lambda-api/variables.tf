variable "custom_domain" {
  description = "Hostname that serves this environment's API, e.g. api.example.com. Empty means only the execute-api URL."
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

variable "lambda_timeout" {
  description = "Function timeout in seconds."
  type        = number
  default     = 30
}

variable "lambda_memory_size" {
  description = "Memory allocated to the function, in MB."
  type        = number
  default     = 1024
}
