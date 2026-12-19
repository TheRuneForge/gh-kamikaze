# REPO.md

Fakta, struktur och lokala kommandon för repositoryt. Agentregler finns i `AGENTS.md`.

## Om repositoryt

gh-kamikaze är en fristående GitHub CLI-extension som skapar en Conventional Commit, pushar en branch och öppnar en pull request med squash auto-merge aktiverat.

- Språk: Go.
- Modul: `github.com/TheRuneForge/gh-kamikaze`.
- Go-version enligt `go.mod`: 1.26.0.
- Standardbranch: `main`.
- Byggmål: `cmd/gh-kamikaze`.

## Struktur

| Sökväg | Innehåll |
|---|---|
| `cmd/gh-kamikaze/` | Extensionens körbara program. |
| `internal/` | Intern implementation och tester. |
| `scripts/release-environment.sh` | Registrerar byggmiljön. |
| `Makefile` | Lokala build-, test-, vet- och installationsmål. |
| `docs/`, `zensical.toml` | Dokumentation och navigation. |
| `requirements-docs.txt` | Låsta dokumentationsberoenden. |
| `renovate.json` | Renovate-konfiguration. |
| `.github/` | CI, dokumentation, release och Actions Lock. |

## Lokala kontroller

Kör från repositoryts rot:

```sh
test -z "$(gofmt -l .)"
bash scripts/release-environment.sh
go test -race ./...
go vet ./...
go build -trimpath ./cmd/gh-kamikaze
```

Dokumentation:

```sh
python3 -m venv .venv-docs
.venv-docs/bin/pip install --require-hashes -r requirements-docs.txt
.venv-docs/bin/zensical build --clean --strict
```

## Beroenden och konfiguration

- Go-beroenden definieras i `go.mod` och låses i `go.sum`.
- `Makefile` innehåller även `make test`, `make vet` och `make build` för vanliga lokala arbetsflöden.
- GitHub CLI krävs för att använda extensionen. AI-generering av commitmeddelanden är ett uttryckligt val och körs via den lokala Claude CLI:n.
- `CHANGELOG.md` och releaseartefakter hanteras av releasekonfigurationen; redigera inte genererad changelog manuellt.
