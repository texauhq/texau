output "backend_url" {
  description = "Backend base URL. The API is under /api/v1."
  value       = local.backend_url
  depends_on  = [terraform_data.deploy]
}

output "storage_url" {
  description = "MinIO public endpoint used in presigned links."
  value       = local.minio_url
}

output "app_url" {
  description = "Web app URL. On this instance when frontend_mode = compose; otherwise frontend_url."
  value       = local.frontend_url
  depends_on  = [terraform_data.deploy]
}

output "frontend_env" {
  description = "frontend_mode = external only: set these on the hosted frontend (for example Vercel) and redeploy it; NEXT_PUBLIC_* values are baked in at build time."
  value = local.frontend_on_instance ? {} : {
    NEXT_PUBLIC_API_URL     = "${local.backend_url}/api/v1"
    NEXT_PUBLIC_STORAGE_URL = local.minio_url
  }
}

output "health_check" {
  description = "Returns the public config (edition, auth provider) once the backend is up."
  value       = "curl ${local.backend_url}/api/v1/config"
}

output "public_ip" {
  description = "Elastic IP of the instance."
  value       = local.public_ip
}

output "instance_id" {
  value = aws_instance.this.id
}

output "deployed_commit" {
  value = data.external.source.result.commit
}

output "shell" {
  description = "Shell on the instance (needs the AWS Session Manager plugin)."
  value       = "aws ssm start-session --region ${var.aws_region} --target ${aws_instance.this.id}"
}

output "release_bucket" {
  value = aws_s3_bucket.release.id
}
