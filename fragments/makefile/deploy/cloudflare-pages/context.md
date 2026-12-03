# Deploy: Cloudflare Pages

`make deploy ENV=<env>` uploads `$(DIST)/` (default `dist/`) with wrangler to
the Pages project `{env}-web-pages-{project}` as its production branch.
Terraform creates the project and, when `CUSTOM_DOMAIN` is set, its domain.
