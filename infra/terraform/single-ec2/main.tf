# =========================================================================
# TexAu on one EC2 instance: the docker-compose stack from the repo root
# (Postgres, Redis, RabbitMQ, MinIO, migrate, backend, workflow).
#
#   terraform apply
#     1. git archive <git_ref> of this repo  -> s3://<bucket>/release/source.tar.gz
#     2. generated .env (secrets, URLs, keys) -> s3://<bucket>/release/texau.env
#     3. EC2 (AL2023, Docker) + Elastic IP + data EBS volume (/data)
#     4. SSM Run Command: /usr/local/bin/texau-deploy
#        (download release, docker compose up -d --build, wait for backend)
#     5. output backend_url
#
# Re-running apply after a new commit (or a changed .env value) redeploys
# the same instance. Docker data lives on the separate data volume, so it
# survives instance replacement. No SSH: use `aws ssm start-session`.
# =========================================================================

locals {
  repo_root  = abspath("${path.module}/../../..")
  source_key = "release/source.tar.gz"
  env_key    = "release/texau.env"

  subnet_id = var.subnet_id != "" ? var.subnet_id : sort(data.aws_subnets.default[0].ids)[0]

  public_ip = aws_eip.this.public_ip
  # Caddy on the instance terminates TLS: the API on 443, MinIO on 9443.
  domain      = var.domain != "" ? var.domain : "${replace(local.public_ip, ".", "-")}.sslip.io"
  backend_url = "https://${local.domain}"
  minio_url   = "https://${local.domain}:9443"

  # Web app: on this instance behind Caddy (compose) or hosted elsewhere (external).
  # Host-based, not path-based: Next.js owns its own /api/* routes.
  frontend_on_instance = var.frontend_mode == "compose"
  app_domain           = var.app_domain != "" ? var.app_domain : "app.${local.domain}"
  frontend_url         = local.frontend_on_instance ? "https://${local.app_domain}" : var.frontend_url
}

data "aws_partition" "current" {}

# -------------------------------------------------------------------------
# Network
# -------------------------------------------------------------------------

data "aws_ec2_instance_type_offerings" "this" {
  location_type = "availability-zone"

  filter {
    name   = "instance-type"
    values = [var.instance_type]
  }
}

data "aws_vpc" "default" {
  count   = var.subnet_id == "" ? 1 : 0
  default = true
}

data "aws_subnets" "default" {
  count = var.subnet_id == "" ? 1 : 0

  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default[0].id]
  }

  filter {
    name   = "availability-zone"
    values = data.aws_ec2_instance_type_offerings.this.locations
  }

  lifecycle {
    postcondition {
      condition     = length(self.ids) > 0
      error_message = "No subnet in the default VPC is in an AZ that offers ${var.instance_type}. Set subnet_id to a public subnet."
    }
  }
}

data "aws_subnet" "selected" {
  id = local.subnet_id
}

resource "aws_security_group" "this" {
  name_prefix = "${var.name}-"
  description = "TexAu single host: HTTPS API and MinIO links via Caddy"
  vpc_id      = data.aws_subnet.selected.vpc_id

  # Let's Encrypt validates over port 80 from many addresses, and Caddy
  # redirects everything else on 80 to HTTPS.
  ingress {
    description = "HTTP (certificate issuance, redirect to HTTPS)"
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  ingress {
    description = "HTTPS API"
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidrs
  }

  ingress {
    description = "HTTPS MinIO (presigned upload/download links)"
    from_port   = 9443
    to_port     = 9443
    protocol    = "tcp"
    cidr_blocks = var.allowed_cidrs
  }

  egress {
    description = "All outbound (image pulls, Go modules, AI providers, SSM)"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = { Name = var.name }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_eip" "this" {
  domain = "vpc"
  tags   = { Name = var.name }
}

# -------------------------------------------------------------------------
# Release bucket: source archive and .env
# -------------------------------------------------------------------------

resource "random_id" "bucket" {
  byte_length = 4
}

resource "aws_s3_bucket" "release" {
  bucket        = "${var.name}-release-${random_id.bucket.hex}"
  force_destroy = true
}

resource "aws_s3_bucket_public_access_block" "release" {
  bucket                  = aws_s3_bucket.release.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_server_side_encryption_configuration" "release" {
  bucket = aws_s3_bucket.release.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Archives committed code only (git archive), so local .env files and
# uncommitted changes are never uploaded.
data "external" "source" {
  program = ["sh", "${path.module}/scripts/build-source.sh"]

  query = {
    repo = local.repo_root
    ref  = var.git_ref
    out  = abspath("${path.module}/build/source.tar.gz")
  }
}

resource "aws_s3_object" "source" {
  bucket      = aws_s3_bucket.release.id
  key         = local.source_key
  source      = data.external.source.result.path
  source_hash = data.external.source.result.commit
  metadata    = { commit = data.external.source.result.commit }

  depends_on = [aws_s3_bucket_server_side_encryption_configuration.release]
}

# -------------------------------------------------------------------------
# Secrets and .env
# -------------------------------------------------------------------------

resource "random_password" "jwt_secret" {
  length  = 64
  special = false
}

# Exactly 32 characters (AES-256 key). Never rotate: stored credentials
# become unreadable.
resource "random_password" "encryption_key" {
  length  = 32
  special = false
}

resource "random_password" "postgres" {
  length  = 32
  special = false
}

resource "random_password" "redis" {
  length  = 32
  special = false
}

resource "random_password" "rabbitmq" {
  length  = 32
  special = false
}

resource "random_password" "minio" {
  length  = 32
  special = false
}

# Backend and workflow talk gRPC over the compose network; every call carries it.
resource "random_password" "grpc_shared_secret" {
  length  = 64
  special = false
}

resource "random_password" "webhook_hmac" {
  length  = 64
  special = false
}

locals {
  env = merge(
    {
      EDITION = "oss"
      # Compose defaults APP_ENV to production, which turns on Redis TLS;
      # the bundled Redis has no TLS and the backend would never start.
      APP_ENV = "selfhost"

      JWT_SECRET           = random_password.jwt_secret.result
      ENCRYPTION_KEY       = random_password.encryption_key.result
      POSTGRES_PASSWORD    = random_password.postgres.result
      REDIS_PASSWORD       = random_password.redis.result
      RABBITMQ_PASSWORD    = random_password.rabbitmq.result
      S3_SECRET_ACCESS_KEY = random_password.minio.result
      WEBHOOK_HMAC_SECRET  = random_password.webhook_hmac.result
      GRPC_SHARED_SECRET   = random_password.grpc_shared_secret.result

      BACKEND_URL        = local.backend_url
      FRONTEND_URL       = local.frontend_url
      S3_PUBLIC_ENDPOINT = local.minio_url
      ALLOW_SIGNUP       = tostring(var.allow_signup)

      # Read by texau-deploy to configure Caddy.
      PUBLIC_DOMAIN = local.domain
      # The compose frontend (.10) and Caddy (.11). Caddy overwrites
      # X-Forwarded-For with the real client address, so per-IP login limits
      # still apply per client.
      TRUSTED_PROXIES = "172.30.20.10,172.30.20.11"

      OPENAI_API_KEY     = var.openai_api_key
      ANTHROPIC_API_KEY  = var.anthropic_api_key
      GEMINI_API_KEY     = var.gemini_api_key
      PERPLEXITY_API_KEY = var.perplexity_api_key
    },
    # Read by texau-deploy: set means Caddy serves the web app on this host.
    # Caddy overwrites X-Forwarded-For, so the web app may trust it.
    local.frontend_on_instance ? {
      APP_DOMAIN          = local.app_domain
      TEXAU_TRUSTED_PROXY = "1"
    } : {},
    var.extra_env,
  )

  env_file = join("", [for k in sort(keys(local.env)) : "${k}=${local.env[k]}\n"])
}

resource "aws_s3_object" "env" {
  bucket       = aws_s3_bucket.release.id
  key          = local.env_key
  content      = local.env_file
  content_type = "text/plain"

  depends_on = [aws_s3_bucket_server_side_encryption_configuration.release]
}

# -------------------------------------------------------------------------
# IAM: SSM (deploy and shell) and read access to the release objects
# -------------------------------------------------------------------------

data "aws_iam_policy_document" "assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "this" {
  name_prefix        = "${var.name}-ec2-"
  assume_role_policy = data.aws_iam_policy_document.assume.json
}

resource "aws_iam_role_policy_attachment" "ssm" {
  role       = aws_iam_role.this.name
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

data "aws_iam_policy_document" "release" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.release.arn}/release/*"]
  }
}

resource "aws_iam_role_policy" "release" {
  name   = "release-read"
  role   = aws_iam_role.this.id
  policy = data.aws_iam_policy_document.release.json
}

resource "aws_iam_instance_profile" "this" {
  name_prefix = "${var.name}-ec2-"
  role        = aws_iam_role.this.name
}

# -------------------------------------------------------------------------
# Instance and data volume
# -------------------------------------------------------------------------

data "aws_ami" "al2023" {
  most_recent = true
  owners      = ["amazon"]

  filter {
    name   = "name"
    values = ["al2023-ami-2023*-x86_64"]
  }

  filter {
    name   = "state"
    values = ["available"]
  }
}

# Docker data root: images and the Postgres, Redis, RabbitMQ and MinIO
# volumes. Separate from the instance so replacing it keeps the data.
resource "aws_ebs_volume" "data" {
  availability_zone = data.aws_subnet.selected.availability_zone
  size              = var.data_volume_size
  type              = "gp3"
  encrypted         = true
  tags              = { Name = "${var.name}-data" }
}

resource "aws_instance" "this" {
  ami                         = data.aws_ami.al2023.id
  instance_type               = var.instance_type
  subnet_id                   = local.subnet_id
  vpc_security_group_ids      = [aws_security_group.this.id]
  iam_instance_profile        = aws_iam_instance_profile.this.name
  associate_public_ip_address = true

  # IMDSv2 only, hop limit 1: containers cannot read the instance role.
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }

  root_block_device {
    volume_size = var.root_volume_size
    volume_type = "gp3"
    encrypted   = true
  }

  user_data = templatefile("${path.module}/templates/user_data.sh.tftpl", {
    volume_serial     = replace(aws_ebs_volume.data.id, "-", "")
    bucket            = aws_s3_bucket.release.id
    region            = var.aws_region
    source_key        = local.source_key
    env_key           = local.env_key
    compose_version   = var.compose_version
    buildx_version    = var.buildx_version
    deploy_script_b64 = filebase64("${path.module}/files/texau-deploy.sh")
  })

  tags = { Name = var.name }

  # A new AMI or bootstrap change must not replace the instance on every apply.
  # Replace it on purpose with: terraform apply -replace=aws_instance.this
  lifecycle {
    ignore_changes = [ami, user_data]
  }
}

resource "aws_volume_attachment" "data" {
  device_name                    = "/dev/sdf"
  volume_id                      = aws_ebs_volume.data.id
  instance_id                    = aws_instance.this.id
  stop_instance_before_detaching = true
}

resource "aws_eip_association" "this" {
  allocation_id = aws_eip.this.id
  instance_id   = aws_instance.this.id
}

# -------------------------------------------------------------------------
# Deploy: runs on create and whenever the instance, commit or .env changes
# -------------------------------------------------------------------------

resource "terraform_data" "deploy" {
  triggers_replace = {
    instance = aws_instance.this.id
    commit   = data.external.source.result.commit
    env      = nonsensitive(sha256(local.env_file))
    script   = filesha256("${path.module}/files/texau-deploy.sh") # a changed deploy script also redeploys
  }

  provisioner "local-exec" {
    command = "sh '${path.module}/scripts/ssm-deploy.sh'"

    environment = {
      AWS_REGION    = var.aws_region
      AWS_PROFILE   = var.aws_profile
      INSTANCE_ID   = aws_instance.this.id
      BACKEND_URL   = local.backend_url
      COMMIT        = data.external.source.result.commit
      DEPLOY_SCRIPT = abspath("${path.module}/files/texau-deploy.sh")
    }
  }

  depends_on = [
    aws_volume_attachment.data,
    aws_eip_association.this,
    aws_s3_object.source,
    aws_s3_object.env,
    aws_iam_role_policy.release,
    aws_iam_role_policy_attachment.ssm,
  ]
}
