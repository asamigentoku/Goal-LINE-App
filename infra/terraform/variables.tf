variable "subscription_id" {
  description = "Azure subscription ID"
  type        = string
}

variable "environment" {
  description = "Deployment environment name"
  type        = string
  default     = "production"
}

variable "location" {
  description = "Azure region"
  type        = string
  default     = "japaneast"
}

variable "project_name" {
  description = "Short project name used in resource names"
  type        = string
  default     = "goalline"
}

variable "sql_admin_login" {
  description = "Azure SQL administrator login"
  type        = string
  default     = "goaladmin"
}

variable "sql_admin_password" {
  description = "Azure SQL administrator password; pass with TF_VAR_sql_admin_password"
  type        = string
  sensitive   = true
}

variable "sql_firewall_rules" {
  description = "Explicit IP ranges allowed to access Azure SQL"
  type = map(object({
    start_ip = string
    end_ip   = string
  }))
  default = {}
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "line_channel_secret" {
  type      = string
  sensitive = true
}

variable "line_channel_access_token" {
  type      = string
  sensitive = true
}

variable "gemini_api_key" {
  type      = string
  sensitive = true
}

variable "youtube_api_key" {
  type      = string
  sensitive = true
}

variable "base_url" {
  description = "Public HTTPS URL used by LINE to load sender images"
  type        = string
  default     = ""
}

variable "api_image" {
  type    = string
  default = "mcr.microsoft.com/azuredocs/containerapps-helloworld:latest"
}

variable "scheduler_image" {
  type    = string
  default = "mcr.microsoft.com/azuredocs/containerapps-helloworld:latest"
}

variable "worker_image" {
  type    = string
  default = "mcr.microsoft.com/azuredocs/containerapps-helloworld:latest"
}
