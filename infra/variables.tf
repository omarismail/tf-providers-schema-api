variable "aws_region" {
  description = "AWS region for regional resources such as S3. CloudFront remains global."
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Name prefix used for AWS resources."
  type        = string
  default     = "tf-provider-schemas-api"
}

variable "bucket_name" {
  description = "Optional exact S3 bucket name. When null, Terraform creates a globally unique bucket with project_name as a prefix."
  type        = string
  default     = null
}

variable "api_prefix" {
  description = "First path segment used by generated API objects."
  type        = string
  default     = "v1"
}

variable "cors_allowed_origins" {
  description = "Origins allowed to read JSON objects from CloudFront."
  type        = list(string)
  default     = ["*"]
}

variable "cloudfront_price_class" {
  description = "CloudFront price class."
  type        = string
  default     = "PriceClass_100"
}

variable "default_ttl_seconds" {
  description = "Default CloudFront cache TTL for schema JSON objects."
  type        = number
  default     = 3600
}

variable "max_ttl_seconds" {
  description = "Maximum CloudFront cache TTL for schema JSON objects."
  type        = number
  default     = 86400
}

variable "tags" {
  description = "Tags applied to supported AWS resources."
  type        = map(string)
  default     = {}
}
