# s3-bucket

A private S3 bucket with the safe settings fixed, not optional:

- every public access block setting on, and ACLs disabled (`BucketOwnerEnforced`);
- SSE-KMS with the customer managed key you pass in, with S3 Bucket Keys to cut KMS calls;
- versioning on, old versions expired after `noncurrent_version_days` (default 90);
- a bucket policy that denies any request not made over TLS.

## Usage
```hcl
module "artifacts" {
  source = "../../modules/s3-bucket"

  name        = "${local.project}-${local.environment}-artifacts"
  kms_key_arn = aws_kms_key.data.arn
}
```

The module has no provider block: it uses the caller's `aws` provider, so the root's `default_tags`
(Project, Environment, Owner, ManagedBy) apply to everything it creates.

## Inputs
| Name | Type | Default | Description |
|---|---|---|---|
| `name` | string | | Globally unique bucket name (3-63 lowercase letters, digits, `.` and `-`) |
| `kms_key_arn` | string | | Customer managed KMS key ARN for SSE-KMS |
| `noncurrent_version_days` | number | `90` | Days to keep old object versions |
| `tags` | map(string) | `{}` | Extra tags for the bucket |

## Outputs
| Name | Description |
|---|---|
| `id` | The bucket name |
| `arn` | The bucket ARN |

## Tests
`tofu test` (run by `scripts/check.sh test`) plans the module against a mocked AWS provider: no
credentials, nothing created.
