## Summary

<!-- Briefly describe what this change does and why it is needed. Link any related issue (e.g., Refs #12). -->

## Verification Checklist

- [ ] Changes stay focused and respect [`COMMUNITY_SCOPE.md`](COMMUNITY_SCOPE.md) boundaries.
- [ ] Developer comments, commit messages, and English documentation remain in English (`node tools/check_repository_language.cjs`).
- [ ] Community scope check passes (`python3 tools/check_community_source.py`).
- [ ] Backend changes pass `go test -race ./...`, `go vet ./...`, and `go build ./...` (if applicable).
- [ ] Frontend changes pass `pnpm run check` and `pnpm run build` (if applicable).
- [ ] No credentials, private endpoints, or sensitive payloads are included in code, fixtures, or screenshots.
