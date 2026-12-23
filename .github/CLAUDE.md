# CLAUDE.md: .github

Scoped context for the CI workflows; the root `CLAUDE.md` rules still apply.

## CI Workflows

- `docker-publish.yml` — builds Docker image, pushes to GHCR on push to main
- `docs-gh-pages.yml` — deploys MkDocs site to gh-pages branch
- Both run on self-hosted runner; docker-publish authenticates to GHCR with
  the job's own `GITHUB_TOKEN` (`packages: write`), not a PAT — a PAT expired
  once and the image silently stopped being published while main stayed green
