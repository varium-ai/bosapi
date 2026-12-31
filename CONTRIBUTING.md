# Contributing

BOS API welcomes bug reports, focused improvements, and translations. Open an
[issue](https://github.com/varium-ai/bosapi/issues) to discuss substantial changes
before implementation. Contributions are provided under the project's
[MIT License](LICENSE); preserve applicable third-party notices.

For a bug report, include the deployed version, reproduction steps, expected and
actual results, and a sanitized request ID or error code. Remove credentials,
customer payloads, private addresses and personal data from logs and screenshots.

Keep changes focused and add regression coverage when changing behavior. Use
English for source comments, developer documentation and new diagnostics.
Product translations and Unicode test fixtures are supported.

## Local checks

```sh
cd frontend
pnpm install --frozen-lockfile
pnpm run check
pnpm run build
cd ../backend
go test -race ./...
go vet ./...
go build ./...
cd ..
node tools/check_repository_language.cjs
python3 tools/check_community_source.py
```

Tests requiring MySQL or Redis must use dedicated disposable databases. Never
point test database variables at a production instance. The default test run
skips integrations that have no explicit test-service configuration.

## Dev container

The repository includes a [Dev Container](https://containers.dev/) definition
in `.devcontainer/`. Open the repository in GitHub Codespaces (**Code** >
**Codespaces** > **Create codespace**) or, with Docker and the VS Code Dev
Containers extension, run **Dev Containers: Reopen in Container**. The
container provides the Go version from `backend/go.mod`, Node.js 22 and the
pnpm version used in CI. On creation it runs `pnpm install --frozen-lockfile`
in `frontend` and `go mod download` in `backend`, so the local checks above run
without further setup.

The container also starts a disposable MySQL 8.4 server (`mysql:3306`, user
`root`, password `bosapi-dev`) and Redis (`redis:6379`). Their data is kept in
memory and discarded when the containers stop. The default test run still skips
the integration tests; to include them, point the test variables at these
services, for example:

```sh
export BOS_TEST_REDIS_ADDR=redis:6379
export BOS_ANALYTICS_TEST_DSN='root:bosapi-dev@tcp(mysql:3306)/bosapi_test?parseTime=true'
```

The other `BOS_*_TEST_DSN` variables are described in the tests that read them.

New features must be evaluated against the community feature scope before they
are copied from the internal product. Review an explicit patch rather than
mirroring the internal repository and its history.

## Release checks

Before publishing a revision, review the community scope, licensing notices,
and private vulnerability-reporting channel, then run:

```sh
python3 tools/check_community_source.py --release --frontend-dist
```

Build the frontend before running the production-bundle check.
