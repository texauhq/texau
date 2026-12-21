terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
    external = {
      source  = "hashicorp/external"
      version = "~> 2.3"
    }
  }

  # State is local (terraform.tfstate in this directory) unless you add a backend.
  # It holds the generated secrets, including ENCRYPTION_KEY: losing it means the
  # next apply generates new ones and stored credentials become unreadable.
  # To keep it in S3 instead:
  #
  # backend "s3" {
  #   bucket       = "<your-state-bucket>"
  #   key          = "texau/single-ec2/terraform.tfstate"
  #   region       = "us-east-1"
  #   encrypt      = true
  #   use_lockfile = true
  # }
}

provider "aws" {
  region  = var.aws_region
  profile = var.aws_profile == "" ? null : var.aws_profile

  allowed_account_ids = var.aws_account_id == "" ? null : [var.aws_account_id]

  default_tags {
    tags = {
      Project   = "texau"
      Stack     = var.name
      ManagedBy = "terraform"
    }
  }
}
