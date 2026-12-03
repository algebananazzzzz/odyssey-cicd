# Deploy: AWS Lambda behind API Gateway

Runs the app as a container-image Lambda function behind an API Gateway HTTP
API. `make deploy ENV=<env>` runs `scripts/deploy-lambda.sh`: build the image
for `linux/amd64`, push it to that env's ECR repository, point the function
at it with `update-function-code`, and wait until the update lands. The image
URI is the script's stdout; everything else goes to stderr.

## Contract

The root `Dockerfile` builds a Lambda image whose handler answers API Gateway
HTTP API (payload 2.0) events with `statusCode`, `headers` and `body`. The
stack fragment ships it. The script derives every name from `ENV`, `PROJECT`
and the caller's AWS identity. `TAG` defaults to `git describe --tags --always`.

## Infra vs deploy

Terraform owns the ECR repository (`{env}-app-ecr-{project}`), the function
(`{env}-app-func-{project}`), its execution role
(`{env}-app-iamrole-{project}-lambda`), and the HTTP API
(`{env}-api-apigw-{project}`) with routes `ANY /` and `ANY /{proxy+}` to the
function and an auto-deploying `$default` stage. On the first apply Terraform
pushes a `placeholder` image so the function can exist before any real image
does; it ignores image changes afterwards. `terraform output api_endpoint`
prints the execute-api URL.

## Custom domain

`CUSTOM_DOMAIN` and `ZONE_NAME` become `custom_domain` and `zone_name` in each
env's tfvars. With a domain set, Terraform issues an ACM certificate validated
through the Route53 zone `zone_name`, maps the domain to the API and points an
alias record at it. The hosted zone must already exist. Empty means the API is
reachable only on its execute-api URL.
