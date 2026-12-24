# Arbetsflödesprofiler och valfritt underhåll

## Actions Lock är ett aktivt val

Standardflödet kör aldrig Actions Lock. Aktivera det direkt:

```sh
gh kamikaze --action-lock
gh kamikaze -al
gh kamikaze --all --action-lock --dry-run
```

När det är aktiverat kör tillägget dessa kommandon i ordning:

1. `gh actions-importer update` (en gång per anrop; en gång för en hel omgång).
2. `gh actions-lock` i varje valt repository.

Actions Lock-tillägget skapar eller uppdaterar sin låsfil när det behövs och gör ingenting om den redan är aktuell. Ändringarna tas med i den vanliga granskade Git-ögonblicksbilden. gh-kamikaze skriver aldrig låsfiler för hand.

## Skapa konfigurationen

Skapa båda konfigurationsfilerna med alla nuvarande förval:

```sh
gh kamikaze config init
```

Konfigurationen skapas alltid i användarens vanliga katalog (`~/.config/gh/extensions/gh-kamikaze/`). Kommandot skapar filerna exklusivt och vägrar skriva över en befintlig konfiguration. Det skapar `config.json` och den tillhörande `gh-kamikaze.conf`. JSON-filen är den normaliserade form som tillägget använder; .conf-filen är lagret för redigering för hand. Båda innehåller standardprofilen med Actions Lock avstängt.

## Egna profiler

Profiler kan namnges i båda konfigurationslagren. Filen för redigering för hand ligger här:

`~/.config/gh/extensions/gh-kamikaze/gh-kamikaze.conf`

Exempel:

```ini
# Aktivera Actions Lock för den här profilen.
PROFILE.workflow-security.ACTION_LOCK=true

# Låt Actions Lock vara avstängt för rutinunderhåll.
PROFILE.routine.ACTION_LOCK=false
```

Samma profilvärden sparas i `config.json` som JSON under `profiles`.

Använd en profil med namn:

```sh
gh kamikaze --profile workflow-security
gh kamikaze --profile routine
```

Den inbyggda profilen `default` lägger inte till några valfria underhållssteg. Utöver `default` finns inga fasta profilnamn; du väljer namn som passar ditt arbetsflöde.

## Företrädesordning

Inställningarna avgörs i denna ordning:

1. Inbyggda förval.
2. Vald profil i konfigurationsfilen.
3. Uttryckliga flaggor på kommandoraden.

Flaggorna vinner alltid. Till exempel stänger `--profile workflow-security --no-action-lock` av Actions Lock för den körningen, medan `--profile routine --action-lock` slår på det.

Båda filerna är valfria. Finns ingen av dem används de inbyggda förvalen. Finns bara den ena skapas den saknade utifrån den. Finns båda men med olika värden ombeds du välja: 1) importera .conf till JSON, 2) exportera JSON till .conf, eller 3) avbryta. Ctrl+C avbryter också. Ingen källa väljs automatiskt. Saknade förval läggs till med ett informationsmeddelande; ogiltiga värden ger fel i stället för att ersättas i tysthet. I interaktivt läge erbjuds `true`, `false (default)` eller avbryt vid ett ogiltigt booleskt värde. Blanksteg runt `=` är valfria och värden kan skrivas utan citattecken eller med enkla eller dubbla. Kommentarer med `#` stöds både på hela rader och sist på en rad. Befintliga kommentarer bevaras när .conf uppdateras.

## Skript- och tyst läge

- Frågor stängs av automatiskt när standard input inte är en terminal; skriptade och omdirigerade körningar väntar aldrig på konfigurationssvar.
- `--no-interactive` stänger uttryckligen av alla frågor. Krävs ett beslut avslutas kommandot med ett fel.
- `--quiet` och `--silent` är alias: de stänger av frågor och informationsutskrifter. Fel syns fortfarande på stderr.
- `--use-default` löser saknade, ogiltiga eller motstridiga konfigurationsvärden med inställningens förval. Motstridiga booleska värden blir `false` (nuvarande förval).
- Strukturfel (trasig JSON, ogiltig konfigurationsstruktur och fel vid läsning eller skrivning av filer) är fortfarande fatala; förval får inte dölja dem.
- `--use-default` godkänner inte commit, push eller skapande av PR. Använd `--yes` separat för obevakad körning.

Exempel:

```sh
gh kamikaze --no-interactive --yes
gh kamikaze --quiet --use-default --yes
```

## Övrigt återanvändbart beteende

- `--all` bearbetar lokala repon under den fasta katalogen `~/github`, ett i taget; inga repon klonas. Sökningen kan inte styras till en godtycklig sökväg.
- Engångsåtgärder på filer, som att ta bort valda workflow-filer eller kopiera en repospecifik workflow, är vanliga ändringar i arbetskatalogen och byggs inte in i profiler.
- Repon utan ändringar hoppas över. Omgångar fortsätter efter att enskilda repon misslyckats och rapporterar antalet klara, överhoppade och misslyckade.

## Säkerhet

Profiler väljer bara valfritt beteende i flödet; de går inte förbi de vanliga skydden för Git och PR. Tillägget återställer, rensar, force-pushar, skriver över grenar eller kastar ändringar i arbetskatalogen aldrig i tysthet. Granska med `--dry-run` innan du använder `--auto`.
