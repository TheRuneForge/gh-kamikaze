# REPO.md

Fakta, struktur och lokala kommandon för repositoryt. Agentregler finns i `AGENTS.md`.

## Om repositoryt

gh-kamikaze är en fristående GitHub CLI-extension som skapar en Conventional Commit, pushar en branch och öppnar en pull request. Squash auto-merge aktiveras om målbranchen kräver statuskontroller eller godkännanden.

- Språk: Go.
- Modul: `github.com/TheRuneForge/gh-kamikaze`.
- Go-version enligt `go.mod`: 1.26.0.
- Standardbranch: `main`. CI körs för PR:er mot `main`.
- Byggmål: `cmd/gh-kamikaze`.

## Struktur

| Sökväg | Innehåll |
|---|---|
| `cmd/gh-kamikaze/` | Extensionens körbara program. |
| `internal/` | Intern implementation och tester. |
| `scripts/release-environment.sh` | Registrerar byggmiljön. |
| `Makefile` | Lokala mål för build, test, vet, clean och install-local. |
| `docs/`, `zensical.toml` | Dokumentation och navigation. |
| `requirements-docs.txt` | Låsta dokumentationsberoenden. |
| `.github/renovate.json` | Renovate-konfiguration. |
| `CHANGELOG.md` | Underhålls för hand. Release-please används inte i det här repositoryt. |
| `.github/` | CI, dokumentation, fynd till issues, release (tagg `v*`) och Actions Lock. |

## Lokala kontroller

Kör från repositoryts rot:

```sh
test -z "$(gofmt -l .)"
bash scripts/release-environment.sh
go test -race ./...
go vet ./...
go build -trimpath ./cmd/gh-kamikaze
```

CI verifierar också `actions.lock` med GitHub CLI-tillägget `github/gh-actions-lock`:

```sh
gh extension install github/gh-actions-lock --pin v0.2.0
gh actions-lock --verify
```

Dokumentation:

```sh
python3 -m venv .venv-docs
.venv-docs/bin/pip install --require-hashes -r requirements-docs.txt
.venv-docs/bin/zensical build --clean --strict
```

### Nya tystningsdirektiv

CI stoppar nya direktiv som tystar skannrar eller lintare i en PR (`.github/workflows/no-suppressions.yml`). Samma kontroll lokalt mot `origin/main` (ingen träff betyder godkänt):

```sh
P=$(sed -n "s/.*grep -Ei '\(.*\)' <<<.*/\1/p" .github/workflows/no-suppressions.yml)
git fetch origin
git diff -U0 origin/main...HEAD -- . ':!.github/workflows/no-suppressions.yml' | grep -Ei "$P" && echo "Fel: nya tystningsdirektiv" || echo "OK"
```

### Skannrar

Repositoryts filer definierar inga säkerhets-, beroende- eller hemlighetsskannrar utöver kontrollerna ovan. Skanning som körs på GitHub är inställningar utanför repositoryt och beskrivs inte här.

## Verktygskedja

CI installerar Go med `actions/setup-go` enligt `go.mod`. Dokumentationsjobbet installerar python3 och python3-venv från Ubuntu APT utan versionslås.

## Dokumentation

- Byggs med Zensical. Konfiguration och navigation ligger i `zensical.toml`.
- Hela den låsta beroendeuppsättningen ligger i `requirements-docs.txt` med exakt version och hashar för alla paket och installeras med `--require-hashes` i `.venv-docs/`. Blanda den inte med applikationens beroenden.
- Python och stödet för virtuella miljöer kommer från Ubuntu APT. Zensical är det enda PyPI-undantaget.
- Dokumentationen publiceras till GitHub Pages från `main`.

## Konfiguration och beroenden

- Go-beroenden definieras i `go.mod` och låses i `go.sum`.
- `make test` kör `go test ./...` utan `-race` och motsvarar därför inte CI. Använd kommandona under Lokala kontroller för CI-likvärdig validering.
- GitHub CLI krävs för att använda extensionen. AI-generering av commitmeddelanden är ett uttryckligt val och körs via den lokala Claude CLI:n.

## Versioner, releaser och beroenden

- Releaser skapas när en `v*`-tagg pushas. Release-workflowen bygger binärerna och bifogar en miljöpost (`release-environment.txt`).
- `CHANGELOG.md` underhålls för hand. Release-please används inte i det här repositoryt.
- Beroenden uppdateras av både Renovate (`.github/renovate.json`) och Dependabot (`gomod`, `github-actions`, `pip`).
- `.github/workflows/actions.lock` skapas av `gh actions-lock` och redigeras inte för hand.

## Fynd till issues

`.github/workflows/fynd-till-issues.yml` skapar och uppdaterar dagligen issues av fynd från code scanning, Dependabot och code quality. Issuen har alla detaljer om fyndet, även kodutdrag och rådata, så att det kan åtgärdas utan behörighet till säkerhetsfliken. Repot är publikt, så issuen är det också.
