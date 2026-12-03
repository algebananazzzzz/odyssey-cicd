variable "schedule_expression" {
  description = "EventBridge Scheduler expression that invokes the function, e.g. rate(1 hour) or cron(0 9 * * ? *). Empty means no schedule."
  type        = string
}

variable "schedule_timezone" {
  description = "Timezone the schedule expression is evaluated in."
  type        = string
  default     = "Asia/Singapore"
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
