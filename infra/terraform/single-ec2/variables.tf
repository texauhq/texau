variable "aws_region" {
  description = "AWS region for every resource."
  type        = string
  default     = "us-east-1"
}

variable "aws_profile" {
  description = "AWS CLI profile used by Terraform and by the deploy step. Empty uses the default credential chain."
  type        = string
  default     = ""
}

variable "aws_account_id" {
  description = "If set, Terraform refuses to run against any other account. Recommended: the default profile on some machines points elsewhere."
  type        = string
  default     = ""
}

variable "name" {
  description = "Prefix for resource names. Lowercase letters, digits and hyphens."
  type        = string
  default     = "texau"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,30}$", var.name))
    error_message = "name must be 2-31 lowercase letters, digits or hyphens, starting with a letter."
  }
}

variable "instance_type" {
  description = "EC2 instance type (x86_64). The images are built on the instance, so keep at least 8 GB of memory."
  type        = string
  default     = "t3.large"
}

variable "root_volume_size" {
  description = "Root volume size in GB (OS, Docker build cache is on the data volume)."
  type        = number
  default     = 30
}

variable "data_volume_size" {
  description = "Data volume size in GB. Holds Docker: images and the Postgres, Redis, RabbitMQ and MinIO volumes."
  type        = number
  default     = 50
}

variable "subnet_id" {
  description = "Public subnet (routes to an internet gateway) for the instance. Empty picks a default-VPC subnet in an AZ that offers instance_type."
  type        = string
  default     = ""
}

variable "allowed_cidrs" {
  description = "CIDRs allowed to reach the API (443) and MinIO links (9443). No default: choose who can reach the instance, for example your office or VPN range. Use [\"0.0.0.0/0\"] only for a deliberately public instance. Port 80 stays open to all for certificate issuance and the HTTPS redirect."
  type        = list(string)

  validation {
    condition     = length(var.allowed_cidrs) > 0 && alltrue([for c in var.allowed_cidrs : can(cidrhost(c, 0))])
    error_message = "allowed_cidrs must list at least one valid CIDR block, for example [\"203.0.113.4/32\"]."
  }
}

variable "domain" {
  description = "Hostname for HTTPS (Caddy, automatic certificate). Point its A record at public_ip first. Empty uses <ip-with-dashes>.sslip.io, which resolves to the Elastic IP with no DNS setup."
  type        = string
  default     = ""
}

variable "git_ref" {
  description = "Git ref of this repo to deploy (branch, tag or commit). Only committed code is deployed."
  type        = string
  default     = "HEAD"
}

variable "frontend_mode" {
  description = "compose: build and run the web app on the instance, served by Caddy at app_domain. external: the web app is hosted elsewhere (for example Vercel) at frontend_url, and the instance runs only the backend."
  type        = string
  default     = "compose"

  validation {
    condition     = contains(["compose", "external"], var.frontend_mode)
    error_message = "frontend_mode must be compose or external."
  }
}

variable "app_domain" {
  description = "Hostname for the web app when frontend_mode = compose. Point its A record at public_ip too. Empty uses app.<domain>, which needs no DNS setup with the sslip.io default."
  type        = string
  default     = ""
}

variable "frontend_url" {
  description = "Browser origin of the web app when frontend_mode = external. CORS allows only this origin. Ignored in compose mode (the app is at https://<app_domain>)."
  type        = string
  default     = "http://localhost:3000"
}

variable "allow_signup" {
  description = "Allow open signup. The first user becomes admin. Set false after inviting your team."
  type        = bool
  default     = true
}

variable "openai_api_key" {
  description = "OpenAI key for AI columns."
  type        = string
  default     = ""
  sensitive   = true
}

variable "anthropic_api_key" {
  description = "Anthropic key for AI columns."
  type        = string
  default     = ""
  sensitive   = true
}

variable "gemini_api_key" {
  description = "Gemini key for AI columns."
  type        = string
  default     = ""
  sensitive   = true
}

variable "perplexity_api_key" {
  description = "Perplexity key for AI columns."
  type        = string
  default     = ""
  sensitive   = true
}

variable "extra_env" {
  description = "Extra .env entries, for example SMTP_* or CRM OAuth apps. Overrides the generated values with the same key."
  type        = map(string)
  default     = {}
  sensitive   = true

  validation {
    condition = alltrue([
      for k, v in var.extra_env : can(regex("^[A-Z_][A-Z0-9_]*$", k)) && !can(regex("[\r\n]", v))
    ])
    error_message = "extra_env keys must be UPPER_SNAKE_CASE and values must be single-line."
  }
}

variable "compose_version" {
  description = "Docker Compose plugin release installed on the instance."
  type        = string
  default     = "v2.32.4"
}

variable "buildx_version" {
  description = "Docker Buildx plugin release installed on the instance."
  type        = string
  default     = "v0.20.1"
}
