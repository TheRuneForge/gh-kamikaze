# Flaggor

| Flagga | Förval | Beskrivning |
|---|---|---|
| `config init` | — | Skapar både `gh-kamikaze.conf` och `config.json` i användarens vanliga konfigurationskatalog; skriver aldrig över. |
| `--profile` | `default` | Väljer den inbyggda standardprofilen eller en egen profil. |
| `--action-lock`, `-al` | `false` | Kör `gh actions-importer update` och sedan `gh actions-lock`. |
| `--no-action-lock` | `false` | Stänger av Actions Lock och går före den valda profilen. |
| `--no-interactive` | `false` | Stänger av frågor; misslyckas om ett beslut krävs. |
| `--quiet`, `--silent` | `false` | Stänger av frågor och informationsutskrifter; fel syns fortfarande. |
| `--use-default` | `false` | Använder förvalen för saknade, ogiltiga eller motstridiga konfigurationsvärden. |
| `--all` | `false` | Bearbetar lokala repon under `~/github`, ett i taget. |
| `--auto` | `false` | Alias för `--yes`; hoppar över bekräftelsefrågorna. |
| `--dry-run` | `false` | Visar den planerade åtgärden utan att ändra repositoryt. |
| `--yes` | `false` | Hoppar över den interaktiva bekräftelsen. Användbart för medveten automatisering. |
| `--message` | skapas lokalt | Anger hela commit-meddelandet och hoppar över genereringen. |
| `--ai` | `false` | Väljer Claude Code CLI för att skapa commit-meddelandet. Kräver `claude` i `PATH`. |
| `--branch` | skapas från commitens ämnesrad | Anger grennamnet uttryckligen. |
| `--base` | upptäckt standardgren | Anger PR:ens basgren uttryckligen. |
| `--remote` | `origin` | Väljer vilken Git-remote som ska pushas till. |
| `--no-auto-merge` | `false` | Skapar PR:en men lämnar den öppen utan auto-merge. |
| `--draft` | `false` | Skapar en PR som utkast. Måste kombineras med `--no-auto-merge`. |
| `--keep-branch` | `false` | Begär inte att grenen tas bort efter en lyckad merge. |
| `--version` | — | Skriver ut tilläggets version. |

Exempel:

```sh
# Se den planerade åtgärden utan att ändra repositoryt
gh kamikaze --dry-run

# Kör utan interaktiv bekräftelse
gh kamikaze --auto

# Skriptläge: inga frågor; misslyckas om konfigurationen kräver ett beslut
gh kamikaze --no-interactive --yes

# Tyst skriptläge där åtgärdbara konfigurationsfel faller tillbaka på förvalen
gh kamikaze --quiet --use-default --yes

# Kör Actions Lock uttryckligen
gh kamikaze -al --dry-run

# Använd en egen profil och gå förbi dess inställning för den här körningen
gh kamikaze --profile workflow-security --no-action-lock

# Välj Claude Code för ett mer beskrivande meddelande
gh kamikaze --ai

# Använd ett eget commit-meddelande
gh kamikaze --message "feat(cli): add repository workflow automation"

# Skapa en PR utan att aktivera auto-merge
gh kamikaze --no-auto-merge

# Rikta uttryckligen mot en annan basgren
gh kamikaze --base release/2.x
```
