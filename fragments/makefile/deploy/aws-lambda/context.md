# Deploy: AWS Lambda

Runs the app as a container-image Lambda function. `make deploy ENV=<env>`
runs `scripts/deploy-lambda.sh`: build the image for `linux/amd64`, push it
to that env's ECR repository, point the function at it with
`update-function-code`, and wait until the update lands. The image URI is
the script's stdout; everything else goes to stderr.

## Contract

The root `Dockerfile` builds a Lambda image: a base from
`public.ecr.aws/lambda/`, with the handler as its `CMD` or entrypoint. The
stack fragment ships it. The script derives every name from `ENV`, `PROJECT`
and the caller's AWS identity; nothing env-specific is committed. `TAG`
defaults to `git describe --tags --always`.

## Infra vs deploy

Terraform owns the ECR repository (`{env}-app-ecr-{project}`), the function
(`{env}-app-func-{project}`), its execution role
(`{env}-app-iamrole-{project}-lambda`) and, when scheduled, the EventBridge
Scheduler schedule and its role. On the first apply Terraform pushes a
`placeholder` image so the function can exist before any real image does; it
ignores image changes afterwards, so deploys never fight Terraform.

Grant the function more AWS access by adding `policy_attachments` or a
`custom_policy` to `module "execution_role"` in `infra/iam.tf`. Timeout and
memory are `lambda_timeout` and `lambda_memory_size` in
`infra/config/<env>.tfvars`.

## Schedule

The `SCHEDULE` input becomes `schedule_expression` in each env's tfvars: an
EventBridge Scheduler expression such as `rate(1 hour)` or
`cron(0 9 * * ? *)`, evaluated in `schedule_timezone` (default
`Asia/Singapore`). Empty means the function runs only when invoked. Change it
per env in the tfvars and apply again.
