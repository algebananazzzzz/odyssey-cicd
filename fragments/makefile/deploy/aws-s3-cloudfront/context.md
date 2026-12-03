# Deploy: S3 + CloudFront

Serves a static build from a private S3 bucket through CloudFront.
`make deploy ENV=<env>` runs `scripts/deploy-s3.sh`: sync `$(DIST)/`
(default `dist/`) to the env's bucket with `--delete`, then invalidate the
distribution. The invalidation id is the script's stdout.

## Infra vs deploy

Terraform owns the bucket (`{env}-web-bucket-{project}`), the distribution
(its comment is `{env}-web-cdn-{project}`, which is how the script finds it),
the origin access control that keeps the bucket private, and a CloudFront
Function (`{env}-web-cffunc-{project}`) that maps `/about/` and `/about` to
`/about/index.html`, since an S3 origin has no directory index. The deploy
only uploads files. `terraform output site_url` prints where the site is
served.

## Custom domain

`CUSTOM_DOMAIN` and `ZONE_NAME` become `custom_domain` and `zone_name` in each
env's tfvars. With a domain set, Terraform issues an ACM certificate in
us-east-1 (the only region CloudFront accepts) validated through the Route53
zone `zone_name`, adds the domain as an alias and points an A record at the
distribution. The hosted zone must already exist.
