# gh-kamikaze

> Från ocommittade ändringar till en pull request med ett kommando. Flera tillfällen till ånger.

`gh-kamikaze` är ett fristående tillägg till GitHub CLI från tredje part (utan koppling till eller godkännande av GitHub) som gör om den aktuella arbetskatalogen till en gren, en Conventional Commit, en pushad gren och en pull request, med squash auto-merge aktiverat om basgrenen kräver statuskontroller eller granskningar.

Trots namnet är det medvetet tråkigt när det gäller säkerhet.

## Vad det gör

Kör detta från roten av ett Git-repository:

```sh
gh kamikaze
```

Som standard gör verktyget följande:

1. Undersöker aktuellt repository, gren, remote och förvald basgren för PR:en.
2. Bygger ett tillfälligt Git-index för att granska **alla stageade, ostageade och ospårade ändringar som inte ignoreras**, utan att ändra ditt riktiga index.
3. Skapar ett försiktigt Conventional Commit-meddelande lokalt utifrån de ändrade filernas sökvägar. Ingen AI-tjänst, nätverksförfrågan eller extra programfil används.
4. Härleder ett grennamn som `kamikaze/verify-workflow-lockfiles` från commitens ämnesrad.
5. Visar den föreslagna åtgärden och ber om bekräftelse.
6. Skapar grenen utan att återställa eller skriva över en befintlig gren.
7. Stagear hela arbetskatalogen och kontrollerar att den inte har ändrats sedan planen togs fram.
8. Skapar en commit och pushar grenen till vald remote.
9. Skapar en PR med `gh pr create --fill-verbose`, så att titel och beskrivning fylls i från commitens ämnesrad och brödtext.
10. Aktiverar GitHubs egen squash auto-merge med `gh pr merge --squash --auto`, om basgrenen kräver statuskontroller eller granskningar.

GitHub tillämpar fortfarande repositoryts obligatoriska granskningar, statuskontroller och rulesets. Det här repositoryt använder ingen merge-kö. Att aktivera auto-merge går **inte** förbi dem. `gh` mergar direkt när inget krävs, så tillägget slår bara på auto-merge om basgrenen kräver statuskontroller eller granskningar; annars, eller om det inte går att läsa, lämnas PR:en öppen. Repositoryt måste tillåta auto-merge och squash-merge; gör det inte det skapas PR:en ändå och tillägget rapporterar att auto-merge misslyckades.

## Krav

- Git 2.23 eller nyare (`git switch` används).
- GitHub CLI (`gh`) inloggat för målrepositoryt (`gh auth status` kontrolleras före varje skrivande åtgärd).
- Ett Git-repository med minst en commit och en remote som går att pusha till (förvalet är `origin`).

Som standard skapas commit-meddelandet deterministiskt och lokalt. De ändrade filernas namn används för en försiktig Conventional Commit-ämnesrad; verktyget försöker inte dra slutsatser om implementationen från källkoden. Det fungerar utan nätverk och kräver inte Claude Code. Vill du ha ett AI-genererat meddelande installerar och loggar du in i Claude Code och väljer det uttryckligen med `--ai`. Då skickas diffen till den lokala processen `claude` via standard input och omfattas av det CLI:ts konfiguration och villkor för datahantering. **Granska diffen innan du använder `--ai` om den kan innehålla hemligheter eller känsliga uppgifter.**

Du kan också ange meddelandet själv:

```sh
gh kamikaze --message "fix(auth): reject expired refresh tokens"
```

Meddelandet måste följa Conventional Commits. Ämnesraden får vara högst 72 tecken och raderna i brödtexten högst 100.

## Installera

När en release har publicerats:

```sh
gh extension install TheRuneForge/gh-kamikaze
```

För lokal utveckling:

```sh
go build -o gh-kamikaze ./cmd/gh-kamikaze
gh extension install .
```

Det lokala bygget skapar den körbara fil i roten som GitHub CLI väntar sig för ett lokalt installerat förkompilerat tillägg. Binären ignoreras av Git.

## Profiler och valfritt underhåll

Actions Lock ingår **inte** i standardflödet. Aktivera det uttryckligen med någon av dessa stavningar:

```sh
gh kamikaze --action-lock
gh kamikaze -al
```

Då körs `gh actions-importer update` följt av `gh actions-lock`. Uppdateringen av importern körs en gång per anrop (en gång för `--all`); Actions Lock körs i varje valt repository. Actions Lock-tillägget skapar eller uppdaterar låsfilen bara när det behövs.

Skapa båda konfigurationslagren med alla nuvarande förval i användarens vanliga konfigurationskatalog (~/.config/gh/extensions/gh-kamikaze/). Kommandot skapar överordnade kataloger och skriver aldrig över befintliga filer:

```sh
gh kamikaze config init
```

Kommandot skapar två filer bredvid varandra:

- `gh-kamikaze.conf`: variabler med kommentarer, avsedda att redigeras för hand.
- `config.json`: normaliserad JSON som tillägget läser.

Actions Lock är avstängt som förval. Du kan lägga till namngivna profiler i vilken som helst av filerna.

Profiler kan definieras i båda konfigurationslagren. Den redigerbara `gh-kamikaze.conf` har en variabel per rad. Varje profils inställning för Actions Lock anges som en variabelsökväg med punkter:

```ini
# Aktivera Actions Lock för den här profilen.
PROFILE.workflow-security.ACTION_LOCK=true

# Låt Actions Lock vara avstängt för rutinunderhåll.
PROFILE.routine.ACTION_LOCK=false
```

Samma inställningar ser ut så här i `config.json`:

```json
{
  "profiles": {
    "workflow-security": {
      "action_lock": true
    },
    "routine": {
      "action_lock": false
    }
  }
}
```

Blanksteg runt `=` är valfria. Värden kan skrivas utan citattecken eller med enkla eller dubbla. Kommentarer med `#` stöds både på hela rader och sist på en rad. Skiljer sig filerna åt frågar tillägget om `.conf` eller JSON ska användas, eller om du vill avbryta. Det väljer aldrig källa i tysthet. Saknade förval läggs till och rapporteras; ogiltiga värden ger fel i stället för att ersättas i tysthet. I interaktivt läge erbjuds `true`, `false (default)` eller avbryt vid ett ogiltigt booleskt värde. Befintliga kommentarer bevaras när filerna uppdateras.

Frågor stängs också av automatiskt när standard input inte är en terminal, så omdirigerade och skriptade körningar väntar aldrig på konfigurationssvar. Använd `--no-interactive` för att uttryckligen kräva det men behålla vanliga utskrifter; ett beslut som inte kan fattas säkert ger ett fel. Använd `--quiet` (eller `--silent`) för att stänga av frågor och informationsutskrifter men behålla fel på stderr. Lägg till `--use-default` för att ta dig förbi saknade, ogiltiga eller motstridiga konfigurationsvärden med förvalen. Strukturfel som trasig JSON och fel vid läsning eller skrivning av filer är fortfarande fatala. `--use-default` godkänner inte Git- och PR-åtgärden; använd `--yes` separat när den ska köras obevakad.

Använd profilerna med namn:

```sh
gh kamikaze --profile workflow-security
gh kamikaze --profile routine
gh kamikaze --profile workflow-security --no-action-lock
gh kamikaze --profile routine --action-lock
```

Den inbyggda profilen `default` lägger inte till några valfria steg. Välj vilka profilnamn du vill. Konfigurationen sparas i användarens vanliga katalog (`~/.config/gh/extensions/gh-kamikaze/`). Den är valfri; finns ingen av filerna används de inbyggda förvalen.

Företrädesordningen är: inbyggda förval, sedan vald konfigurationsprofil, sedan uttryckliga flaggor på kommandoraden. Flaggorna vinner alltid. `--no-action-lock` stänger av en profils inställning för Actions Lock; `--action-lock` (eller `-al`) slår på den.

Använd `--all` för att bearbeta lokala repon under `~/github`, ett i taget. Sökroten är låst till den katalogen så att sökningen inte kan styras till en godtycklig sökväg. Repon utan ändringar hoppas över; fel rapporteras medan övriga repon fortsätter. Engångsåtgärder på filer, som att ta bort valda workflow-filer eller kopiera en repospecifik `stale.yml`, är vanliga ändringar i arbetskatalogen och byggs inte in i profiler.

## Flaggor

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

## Säkerhetsmodell

Kommandot är medvetet bestämt, men det ska inte förstöra något:

- Det använder aldrig `git switch -C`, `git reset`, `git clean`, force-push eller överskrivning av grenar.
- Det vägrar att återanvända namnet på en befintlig lokal eller fjärrgren.
- Det ändrar inte ditt riktiga Git-index när planen tas fram eller vid `--dry-run`.
- Det ber om bekräftelse före commit, push, skapande av PR och aktivering av auto-merge. `--yes` är ett uttryckligt sätt att välja bort frågan.
- Det kontrollerar före commit att den stageade ögonblicksbilden fortfarande stämmer med den granskade diffen.
- Det stannar vid första misslyckade steg och rapporterar vad som redan har hänt. Det försöker inte med någon spekulativ återställning som kan förstöra arbete.
- Det vägrar att köra under en pågående merge, rebase, cherry-pick eller revert.
- Före en underförstådd PR kontrolleras att den lokala spårningsgrenen för standardgrenen finns och är aktuell. Verktyget vägrar att köra från en inaktuell lokal basgren, eller från en annan gren än standardgrenen som redan har commits som saknas i standardgrenen. Ange `--base` för att uttryckligen välja en staplad PR.
- Har standardgrenen själv lokala commits som inte finns på remoten rapporteras hur många som också följer med i PR:en innan du tillfrågas.
- Auto-merge är aktiverat som standard, men det är fortfarande GitHub som bedömer alla krav för merge.

Semantiken i `git add -A` är avsiktlig: varje ändring i arbetskatalogen som inte ignoreras tas med i den enda commiten, även ändringar som redan var stageade. Granska `git status` innan du kör kommandot. Vill du dela upp orelaterade ändringar gör du det innan du använder `gh kamikaze`.

### Återhämtning vid fel

Tillägget döljer inte att något bara delvis har genomförts:

- Misslyckas skapandet av grenen lämnas aktuell gren och arbetskatalog orörda.
- Misslyckas commiten finns den nya grenen och de stageade ändringarna kvar så att du kan rätta.
- Misslyckas pushen finns den lokala commiten kvar på den nya grenen.
- Misslyckas skapandet av PR:en finns den pushade grenen kvar; försök igen med `gh pr create --fill-verbose`.
- Misslyckas auto-merge förblir PR:en öppen och dess URL skrivs ut i felmeddelandet.

## Pull request-innehåll

`--fill-verbose` använder commitens ämnesrad som PR-titel och commit-meddelandet som PR-beskrivning. Det skapas ingen andra, fristående AI-sammanfattning, så commiten och PR:en säger samma sak. Repositoryts egna PR-mallar förs för närvarande inte in i den genererade beskrivningen.

## Underlag om releasemiljön

Varje CI-körning laddar upp artefakten `environment-record` med runner-avbild, operativsystem, verktygsversioner, Git-commit och en förteckning över installerade Debian-paket. Releaseworkflowet bifogar samma fil `release-environment.txt` till varje publicerad GitHub-release. Mer om innehåll och lagringstid finns i [Release- och byggunderlag](docs/RELEASES.md).

## Utveckling

```sh
make test
make build
./gh-kamikaze --help
```

Kör testsviten och den statiska analysen:

```sh
go test ./...
go vet ./...
```

Projektet har få externa Go-moduler: `github.com/gofrs/flock`, `golang.org/x/term` och `gopkg.in/yaml.v3` (se `go.mod`).

### Policy för leveranskedjan i workflows

Workflow-filerna använder avsiktligt läsbara releasetaggar i stället för att upprepa SHA-låsningar i YAML. `.github/workflows/actions.lock` anger de exakta commiterna och transitiva action-beroendena. GitHub räknar uttryckligen en giltig låsfil som att den separata policyn **Require actions to be pinned to a full-length commit SHA** är uppfylld för anslutna workflows; YAML-filerna behöver inga SHA-referenser. Därför går båda policyerna att kombinera utan att botar måste skriva om `uses:`-raderna. Se [GitHubs dokumentation om låsfiler](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles) och [Bidra](CONTRIBUTING.md).

Låsfilen skapas med det officiella tillägget `gh actions-lock` och skrivs aldrig för hand. CI verifierar den automatiskt.

## Licens

MIT. Se [LICENSE](LICENSE).

## Sponsorer och stöd till öppen källkod

<p align="center">
  <a href="https://www.coderabbit.ai/oss">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://www.coderabbit.ai/content/assets/white-typemark.svg">
      <img src="https://www.coderabbit.ai/content/assets/orange-typemark.svg" width="280" alt="CodeRabbit">
    </picture>
  </a>
</p>

<p align="center"><strong>CodeRabbit · Stöd för kodgranskning i öppen källkod</strong><br>
AI-stödda granskningar av pull requests via CodeRabbits program för öppen källkod för publika repon som uppfyller villkoren.</p>

> **Öppenhet:** Produktåtkomst, gratisplaner och rätt att delta i program för öppen källkod är inte samma sak som direkt ekonomisk sponsring. Avsnittet innebär inget penningbidrag eller godkännande om det inte uttryckligen anges.

### Verktyg och tjänster

| Område | Leverantör | Stöd eller erbjudande |
| --- | --- | --- |
| Kodgranskning och AI | [DeepSource](https://deepsource.com/pricing/) | Plan för öppen källkod för publika repon; AI Review och Autofix debiteras efter användning. |
| Kodgranskning och AI | [OpenAI / Codex](https://developers.openai.com/community/codex-for-oss) | Codex for Open Source tar emot ansökningar från maintainers; förmånerna beror på urvalet. |
| Kodgranskning och AI | [Anthropic / Claude](https://claude.com/contact-sales/claude-for-oss) | Claude for Open Source ger förmåner till utvalda maintainers som uppfyller villkoren. |
| Säkerhet och kvalitet | [Semgrep](https://semgrep.dev/pricing/) | Gratisutgåva för skanning av kod och leveranskedja; planens begränsningar gäller. |
| Säkerhet och kvalitet | [Socket](https://socket.dev/use-case/open-source-security) | Riskanalys av beroenden i öppen källkod, med en lokal brandväggsprodukt som tillval. |
| Säkerhet och kvalitet | [SonarSource](https://www.sonarsource.com/open-source/) | SonarQube Clouds erbjudande för öppen källkod till projekt som uppfyller villkoren. |
| Säkerhet och kvalitet | [Mend / Renovate](https://github.com/apps/renovate) | Renovates kostnadsfria GitHub-app för publika och privata repon; kan även driftas själv. |
| Infrastruktur | [Cloudflare](https://www.cloudflare.com/lp/project-alexandria/) | Krediter via Project Alexandria för projekt som uppfyller villkoren; Workers Builds har även en kvot i gratisplanen. |
| Infrastruktur | [Docker](https://www.docker.com/community/open-source/-application/) | Programmet Sponsored Open Source för projekt som uppfyller villkoren; godkännande krävs. |
| Infrastruktur och samarbete | [GitHub](https://github.com/) | Är värd för repona och samarbetsverktygen. GitHub Sponsors är en finansieringsplattform, inte sponsring från GitHub. |
| Samarbete | [Slack](https://slack.com/pricing) | Gratisplan för samarbete i team; en allmän gratisnivå, inte särskild sponsring av öppen källkod. |

Verktygen och erbjudandena ovan är erkännanden för hela organisationen; tillgänglighet, villkor och gränser skiljer sig mellan leverantörerna och kan ändras. Alla produkter är inte nödvändigtvis aktiverade i alla repon.
