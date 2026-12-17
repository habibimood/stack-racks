# Contributing

Thanks for your interest in Stack Racks. Bug reports, fixes, and focused improvements are welcome.

By contributing, you agree that your contribution is licensed under the project's [PolyForm Noncommercial 1.0.0](LICENSE) license.

## Before you start

- **Read [`CLAUDE.md`](CLAUDE.md) and [`SKILLS.md`](SKILLS.md).** They hold the project's hard rules, design decisions, and step-by-step recipes (new endpoint, migration, web screen, Android screen). They are written for both people and AI coding agents.
- **Open an issue first** for anything bigger than a small fix, so we can agree on the approach before you write it.
- **Scope:** the app is deliberately single-user, self-hosted, and Tailscale-only. Multi-user accounts, public hosting, and new third-party services are out of scope.

## Ground rules

These are the ones most likely to come up in review (the full list is in `CLAUDE.md`):

- Money is `int64` cents everywhere. No floats, in any language.
- Never commit secrets, `.env`, database files, or real financial data. Test fixtures must be made up.
- Never log tokens, passwords, account numbers, or transaction details.
- The server owns the logic (budgets, reports, transfer detection). Clients render JSON.
- `docs/openapi.yaml` is the source of truth for the API. Change it first, then regenerate the clients. Never hand-edit generated code.
- Migrations are forward-only. Never edit one that has been released.
- Ask before adding a dependency, and say why it's needed and what the alternative is.

## Workflow

1. Fork, then create a branch named `feat/…`, `fix/…`, or `chore/…` (3 words or fewer).
2. Write tests with the code, and run them:
   - backend: `go test ./...` and `go vet ./...` (from `backend/`)
   - web: `npm test`, `npm run lint`, `npm run build` (from `web/`)
   - Android: `./gradlew :app:testDebugUnitTest :app:lintDebug` (from `android/`)
3. Commit messages start with `feat:`, `fix:`, or `chore:` and a short summary.
4. Open a pull request against `main`. Say what changed, what you tested, and what you didn't.

## Security issues

Please don't open a public issue for a vulnerability. Use GitHub's private vulnerability reporting (the repository's **Security** tab).
