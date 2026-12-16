# Contributing to vopinion

Thanks for contributing! Bug reports, feature proposals, and pull requests are welcome.

## Setup

```bash
git clone https://github.com/K1NGS1LVER/vopinion.git
cd vopinion
make build
```

The web frontend lives in `web/` and requires Node.js. Install dependencies once:

```bash
cd web && npm ci
```

## Running the test ladder

```bash
make test           # web → unit → integration → eval → e2e
make test-web       # frontend typecheck + lint + vitest
make test-unit
make test-integration
make test-eval
make test-e2e
make test-docker    # needs Docker/Colima
```

Go formatting and vet must be clean:

```bash
gofmt -l ./cmd ./internal   # expect no output
go vet ./...
```

## Submitting changes

1. Fork the repo and create a feature branch from `main`.
2. Make your change, with tests for any new behavior.
3. Run the full test ladder (`make test`) and confirm it is green.
4. Open a pull request against `main`. Describe what changed, why, and how to verify it.

All pull requests must pass the test ladder before review.

## Code of conduct

This project follows the [Contributor Covenant Code of Conduct](CODE_OF_CONDUCT.md). By participating you agree to abide by its terms.
