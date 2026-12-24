# Bidra

Bidrag är välkomna. Håll ändringarna avgränsade och förklara i pull requesten vad användaren märker av.

## Innan du öppnar en pull request

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
go build ./cmd/gh-kamikaze
```

## Förväntningar på utformningen

- Föredra Go:s standardbibliotek; lägg inte till beroenden för enkel process- eller stränghantering.
- Kasta eller skriv aldrig om en användares arbetskatalog, index, commits eller grenar i tysthet.
- Force-pusha aldrig och gå aldrig förbi GitHubs grenskydd.
- Håll externa sidoeffekter ordnade och rapportera korrekt vad som delvis genomförts.
- Lägg till tester för validering av argument, grennamn, felhantering och tillståndsövergångar i Git.
- Dokumentera varje ny flagga och dess förval.

## Pull requests

Använd en titel i Conventional Commit-stil. Beskriv problemet, vad som ändras i beteendet, vilka tester som körts och eventuella följder för säkerhet eller kompatibilitet.

## Låsning av GitHub Actions-beroenden

Behåll läsbara, granskade releasetaggar i workflowens `uses:`-referenser. Workflowens låsfil är källan till de oföränderliga commit-låsningarna, inklusive transitiva action-beroenden. SHA-lås inte actions för hand i YAML när de täcks av låsfilen. När ett workflow läggs till eller ändras ska en maintainer generera om låsfilen med det officiella tillägget:

```sh
gh extension install github/gh-actions-lock
gh actions-lock
gh actions-lock --verify
```

Redigera inte `.github/workflows/actions.lock` för hand. Generera den med ett inloggat GitHub CLI och committa den tillsammans med workflow-ändringarna. CI-workflowet kör `gh actions-lock --verify` automatiskt.
