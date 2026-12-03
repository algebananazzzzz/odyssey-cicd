data "aws_region" "current" {}

resource "aws_ecr_repository" "this" {
  name                 = "${var.env}-app-ecr-${var.project_code}"
  image_tag_mutability = "IMMUTABLE"
  force_delete         = true

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "this" {
  repository = aws_ecr_repository.this.name

  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Expire untagged images"
      selection = {
        tagStatus   = "untagged"
        countType   = "sinceImagePushed"
        countUnit   = "days"
        countNumber = 7
      }
      action = { type = "expire" }
    }]
  })
}

# A Lambda image function cannot be created without an image, and the real
# image only exists after `make deploy`. This pushes a stand-in once so the
# first apply succeeds; the deploy that follows in the same job replaces it.
resource "terraform_data" "placeholder_image" {
  input = aws_ecr_repository.this.repository_url

  provisioner "local-exec" {
    command     = <<-EOT
      set -euo pipefail
      registry="${split("/", aws_ecr_repository.this.repository_url)[0]}"
      aws ecr get-login-password --region ${data.aws_region.current.region} |
        docker login --username AWS --password-stdin "$registry"
      tmp="$(mktemp -d)"
      trap 'rm -rf "$tmp"' EXIT
      printf 'FROM alpine:3.20\nCMD ["echo", "placeholder"]\n' > "$tmp/Dockerfile"
      docker build --platform linux/amd64 -t ${aws_ecr_repository.this.repository_url}:placeholder "$tmp"
      docker push ${aws_ecr_repository.this.repository_url}:placeholder
    EOT
    interpreter = ["bash", "-c"]
  }
}
