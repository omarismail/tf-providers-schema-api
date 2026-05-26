locals {
  name      = var.project_name
  origin_id = "${var.project_name}-s3-origin"

  common_tags = merge(var.tags, {
    Project = var.project_name
  })
}

resource "aws_s3_bucket" "api" {
  bucket        = var.bucket_name
  bucket_prefix = var.bucket_name == null ? "${local.name}-" : null

  tags = local.common_tags
}

resource "aws_s3_bucket_versioning" "api" {
  bucket = aws_s3_bucket.api.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_public_access_block" "api" {
  bucket = aws_s3_bucket.api.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "api" {
  bucket = aws_s3_bucket.api.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "api" {
  bucket = aws_s3_bucket.api.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_cloudfront_origin_access_control" "api" {
  name                              = "${local.name}-oac"
  description                       = "OAC for Terraform provider schema API bucket"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

resource "aws_cloudfront_cache_policy" "api" {
  name        = "${local.name}-json-cache"
  comment     = "Cache policy for static Terraform provider schema JSON"
  default_ttl = var.default_ttl_seconds
  max_ttl     = var.max_ttl_seconds
  min_ttl     = 0

  parameters_in_cache_key_and_forwarded_to_origin {
    enable_accept_encoding_brotli = true
    enable_accept_encoding_gzip   = true

    cookies_config {
      cookie_behavior = "none"
    }

    headers_config {
      header_behavior = "none"
    }

    query_strings_config {
      query_string_behavior = "none"
    }
  }
}

resource "aws_cloudfront_response_headers_policy" "api" {
  name    = "${local.name}-json-response-headers"
  comment = "CORS and security headers for static schema JSON"

  cors_config {
    access_control_allow_credentials = false

    access_control_allow_headers {
      items = ["*"]
    }

    access_control_allow_methods {
      items = ["GET", "HEAD", "OPTIONS"]
    }

    access_control_allow_origins {
      items = var.cors_allowed_origins
    }

    origin_override = true
  }

  security_headers_config {
    content_type_options {
      override = true
    }
  }
}

resource "aws_cloudfront_distribution" "api" {
  enabled         = true
  is_ipv6_enabled = true
  comment         = "Static Terraform provider schema API"
  price_class     = var.cloudfront_price_class
  http_version    = "http2and3"

  origin {
    domain_name              = aws_s3_bucket.api.bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.api.id
    origin_id                = local.origin_id
  }

  default_cache_behavior {
    target_origin_id           = local.origin_id
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD", "OPTIONS"]
    cached_methods             = ["GET", "HEAD", "OPTIONS"]
    compress                   = true
    cache_policy_id            = aws_cloudfront_cache_policy.api.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.api.id
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
  }

  tags = local.common_tags
}

data "aws_iam_policy_document" "cloudfront_s3_access" {
  statement {
    sid     = "AllowCloudFrontGetObjects"
    actions = ["s3:GetObject"]

    resources = [
      "${aws_s3_bucket.api.arn}/*"
    ]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.api.arn]
    }
  }

  statement {
    sid     = "AllowCloudFrontListBucketFor404s"
    actions = ["s3:ListBucket"]

    resources = [
      aws_s3_bucket.api.arn
    ]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.api.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "api" {
  bucket = aws_s3_bucket.api.id
  policy = data.aws_iam_policy_document.cloudfront_s3_access.json

  depends_on = [
    aws_s3_bucket_public_access_block.api
  ]
}
