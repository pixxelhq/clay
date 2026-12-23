# Block Assets Management Example

This example demonstrates how to use Clay's block asset management feature to upload, list, and download assets associated with your blocks.

## Prerequisites

- Clay CLI installed
- An S3 bucket created
- AWS credentials configured. The `clay block assets` commands only support
  AWS S3 virtual-hosted HTTPS URLs — runtime block I/O can use any
  S3-compatible backend, but asset management is AWS-S3-specific.
  Any credential source the AWS SDK recognises works:
  environment variables (`AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY`),
  `AWS_PROFILE` + `~/.aws/config` (including SSO profiles), or IAM instance
  roles. See the [Authentication](#authentication) section below for details.

## Usage Examples

### 1. Upload Assets

Upload a single file:
```bash
clay block assets upload ./block.pkl \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/
```

Upload a directory. Its contents go under `--url`; the directory name `weights` is not added:
```bash
clay block assets upload ./weights \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/
```

Upload catalog media. Each file in the `media:` section of `catalog.yaml` is uploaded to `<--url>/<key>/<filename>`. Then a copy of `catalog.yaml`, with each `media:` value set to its uploaded URL, is uploaded next to the media, and its URL is printed for `clay publish --catalog-url`. Your `catalog.yaml` is not changed. Run it from the model repo root. It reads `catalog.yaml` from the current directory and takes no path argument:
```bash
clay block assets upload-catalog \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/
```

### 2. List Assets

List the assets whose keys start with the path in `--url` (end it with `/` to list one folder). The list is printed to standard error:
```bash
clay block assets list \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/
```

### 3. Download Assets

Download a specific asset:
```bash
clay block assets download \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/block.pkl
```

Download to a specific location:
```bash
clay block assets download \
  --url https://my-clay-assets.s3.us-east-1.amazonaws.com/image-classifier/v1.0.0/configs/inference.yaml \
  --output ./my-config.yaml
```

## URL Format

All commands take a single `--url` flag, in either form:

```
s3://<bucket>/<prefix>/
https://<bucket>.s3.<region>.amazonaws.com/<prefix>/
```

An `s3://` URL takes its region from `AWS_REGION` or your AWS profile, and its endpoint from `AWS_ENDPOINT_URL`, if set. With an endpoint and no region, the region is `us-east-1`. In the `https://` form, the bucket and region are parsed from the hostname, and bucket names with dots are not supported. `upload-catalog` takes only the `https://` form.

## Authentication

### AWS S3
Set AWS credentials using environment variables:
```bash
export AWS_ACCESS_KEY_ID=your-key-id
export AWS_SECRET_ACCESS_KEY=your-secret-key
```

Or use AWS CLI configuration, or a named profile with `AWS_PROFILE` (SSO profiles work too):
```bash
aws configure
```

With an `https://` URL, the region comes from the `--url` host and `AWS_REGION` is not needed. With an `s3://` URL, set `AWS_REGION` or use a profile that has a region, unless `AWS_ENDPOINT_URL` is set.

## Best Practices

1. Encode your layout directly in the `--url` (e.g. `.../blocks/<name>/<version>/`). The CLI does not impose a convention.
2. Keep related assets together in directories and upload them in a single call.
3. Never commit credentials to version control; prefer IAM roles.
4. Compress large files before uploading when appropriate.
