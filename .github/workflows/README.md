# GitHub Actions CI/CD

## Workflows

### CI Pipeline (`ci.yml`)

Runs on:

- Pull requests to `main` or `develop`
- Pushes to `main` or `develop`
- Manual workflow dispatch

`ci.yml` calls the shared `go-ci.yml` in [GunarsK-portfolio/workflows][workflows]
with `image: false`; the workflows README lists its jobs.

[workflows]: https://github.com/GunarsK-portfolio/workflows
