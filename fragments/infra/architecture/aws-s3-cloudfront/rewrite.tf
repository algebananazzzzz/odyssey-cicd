# The bucket is a private S3 REST origin, which has no directory index: a
# request for /about/ or /about would 403 where the site has about/index.html.
resource "aws_cloudfront_function" "rewrite" {
  name    = "${var.env}-web-cffunc-${var.project_code}"
  runtime = "cloudfront-js-2.0"
  publish = true
  code    = <<-EOT
    function handler(event) {
      var request = event.request;
      var uri = request.uri;
      if (uri.endsWith("/")) {
        request.uri = uri + "index.html";
      } else if (!uri.split("/").pop().includes(".")) {
        request.uri = uri + "/index.html";
      }
      return request;
    }
  EOT
}
