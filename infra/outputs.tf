output "bucket_name" {
  description = "S3 bucket that stores generated schema JSON objects."
  value       = aws_s3_bucket.api.bucket
}

output "bucket_arn" {
  description = "ARN of the schema API S3 bucket."
  value       = aws_s3_bucket.api.arn
}

output "cloudfront_distribution_id" {
  description = "CloudFront distribution ID."
  value       = aws_cloudfront_distribution.api.id
}

output "cloudfront_distribution_domain_name" {
  description = "CloudFront distribution domain name."
  value       = aws_cloudfront_distribution.api.domain_name
}

output "api_base_url" {
  description = "Base URL for generated API objects."
  value       = "https://${aws_cloudfront_distribution.api.domain_name}/${var.api_prefix}"
}

output "provider_api_base_path" {
  description = "Base API path under which provider/version objects are published."
  value       = "/${var.api_prefix}/providers"
}
