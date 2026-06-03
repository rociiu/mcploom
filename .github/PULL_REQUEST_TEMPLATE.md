<!-- Thanks for contributing to MCPLoom! Keep PRs small and focused. -->

## Summary

<!-- What does this change and why? Link the issue it closes. -->

Closes #

## Changes

-

## Checklist

- [ ] `gofmt`, `go vet`, and `staticcheck` are clean
- [ ] `make test` passes (and integration tests if I touched HTTP/store/runtime)
- [ ] Frontend (if touched): `npm test`, `npm run typecheck`, `npm run build` pass
- [ ] Added/updated tests for new behavior
- [ ] Updated docs (`docs/`, `.env.example`, README) for any public surface change
- [ ] No secrets, credentials, or `.env` files committed
- [ ] Preserved the invariants in `AGENTS.md` (workspace scoping; secrets never
      reach clients; `runtime.Invalidate` after tool/auth/integration/endpoint changes)
