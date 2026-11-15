# Contributing

- Go 1.27 or newer. `go test ./...` must pass; `gofmt` and `go vet` must be clean.
- Tests first: write the failing test, watch it fail, then write the code.
- Conventional Commits in English, small and atomic.
- `lefthook install` sets up the pre-commit checks (format, vet, tests, gitleaks).
- A rule is a check in `internal/rules` plus its data in `rules/rules.yaml`. Changing texts or severities needs no code.
  The three reference examples in `testdata/` are shared with compose-city: if a rule changes their result, update
  `testdata/cases/expected.json` in the same commit and say why.
