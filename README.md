# Terraform Provider Schemas Static API

This repository publishes Terraform provider schema JSON as a stateless static API.
Every API response is a JSON object stored in S3 and served through CloudFront. There
is no Lambda, API Gateway, database, or runtime filtering service.

## Layout

Generated objects use this key pattern:

```text
v1/providers/{host}/{namespace}/{provider}/{version}/...
```

For `hashicorp/aws` version `5.31.0`, the canonical provider source is
`registry.terraform.io/hashicorp/aws`, so the version root is:

```text
v1/providers/registry.terraform.io/hashicorp/aws/5.31.0/
```

Static API paths under that root:

| Object | Path |
| --- | --- |
| Version index | `index.json` |
| Full Terraform schema JSON | `full.json` |
| Provider schema | `provider.json` |
| Provider meta schema, when present | `provider-meta.json` |
| Resource schema | `resources/{resource_type}.json` |
| Data source schema | `data-sources/{data_source_type}.json` |
| Ephemeral resource schema, when present | `ephemeral-resources/{type}.json` |
| Provider function schema, when present | `functions/{function_name}.json` |
| Unknown map-like schema categories | `categories/{terraform_field}/{type}.json` |
| Unknown singleton categories | `categories/{terraform_field}.json` |

The resource and data source paths cover the same practical lookup as filtering a
provider schema by provider, kind, and type, but with direct static paths:

```text
GET /v1/providers/registry.terraform.io/hashicorp/aws/5.31.0/resources/aws_instance.json
GET /v1/providers/registry.terraform.io/hashicorp/aws/5.31.0/data-sources/aws_ami.json
```

Each generated file is an envelope:

```json
{
  "metadata": {
    "provider_source": "registry.terraform.io/hashicorp/aws",
    "provider_version": "5.31.0",
    "kind": "resource",
    "type": "aws_instance",
    "source_schema_path": "$.provider_schemas[\"registry.terraform.io/hashicorp/aws\"].resource_schemas[\"aws_instance\"]",
    "terraform_format_version": "1.0",
    "generated_at": "2026-05-26T12:00:00Z"
  },
  "schema": {}
}
```

The `schema` field contains the exact Terraform schema fragment for focused files.
For `full.json`, `schema` contains the complete `terraform providers schema -json`
document.

Empty or missing categories are deliberate:

- `index.json` lists known categories with `count: 0` when Terraform returned an
  empty or missing schema map.
- The publisher does not create placeholder objects for missing resource, data
  source, function, or other type names.
- CloudFront reads through a private S3 bucket. The bucket policy grants CloudFront
  `s3:ListBucket` so missing objects return S3/CloudFront 404 behavior instead of
  being confused with private-object 403 behavior.

## Provider Manifest

`providers.manifest.json` is the repo-managed list of provider/version pairs to
publish:

```json
{
  "prefix": "v1",
  "providers": [
    {"source": "hashicorp/random", "version": "3.6.2"},
    {"source": "hashicorp/tls", "version": "4.0.5"},
    {"source": "hashicorp/aws", "version": "5.31.0"}
  ]
}
```

Two-part provider addresses are normalized to Terraform's registry host, so
`hashicorp/random` becomes `registry.terraform.io/hashicorp/random`.

## CLI

The publisher uses the Terraform CLI to obtain the full provider schema and a
stdlib-only S3 client to upload generated JSON objects. Local generation does not
require AWS credentials.

Generate objects locally:

```sh
go run ./cmd/tf-schema-publisher generate \
  -provider hashicorp/random \
  -version 3.6.2 \
  -out dist/schema-api
```

Publish one provider/version to S3:

```sh
AWS_ACCESS_KEY_ID=... AWS_SECRET_ACCESS_KEY=... AWS_REGION=us-east-1 \
go run ./cmd/tf-schema-publisher publish \
  -provider hashicorp/random \
  -version 3.6.2 \
  -bucket "$(terraform -chdir=infra output -raw bucket_name)"
```

Publish every provider/version in the manifest:

```sh
AWS_ACCESS_KEY_ID=... AWS_SECRET_ACCESS_KEY=... AWS_REGION=us-east-1 \
go run ./cmd/tf-schema-publisher publish-manifest \
  -manifest providers.manifest.json \
  -bucket "$(terraform -chdir=infra output -raw bucket_name)"
```

Useful flags:

- `-prefix` changes the key prefix. It defaults to `v1`.
- `-schema-file` reads an existing `terraform providers schema -json` file instead
  of running Terraform.
- `-terraform-bin` points at a Terraform binary other than `terraform`.
- `-endpoint-url` targets an S3-compatible endpoint for publishing tests.

## Terraform Infrastructure

The Terraform in `infra/` creates:

- a private S3 bucket for JSON objects
- S3 bucket versioning, public access blocking, bucket-owner-enforced ownership,
  and AES256 server-side encryption
- a CloudFront distribution with Origin Access Control
- CORS/security response headers and a cache policy for static JSON
- a bucket policy allowing only that CloudFront distribution to read objects
- outputs for the bucket, CloudFront distribution, and API base URL

Validate and format locally:

```sh
terraform -chdir=infra fmt -check
terraform -chdir=infra init -backend=false
terraform -chdir=infra validate
```

The local validation commands do not require live AWS credentials, though
`terraform init` may need network access to download the AWS provider if it is not
already cached. Do not run `terraform apply` unless you intend to create AWS
resources.

## Development

Run Go tests:

```sh
go test ./...
```

The focused tests cover provider source normalization, object key generation,
schema splitting, index contents, manifest loading, and S3 signing header inputs.
