# Krav

- Git 2.23 eller nyare (`git switch` används).
- GitHub CLI (`gh`) inloggat för målrepositoryt (`gh auth status` kontrolleras före varje skrivande åtgärd).
- Ett Git-repository med minst en commit och en remote som går att pusha till (förvalet är `origin`).

Som standard skapas commit-meddelandet deterministiskt och lokalt. De ändrade filernas namn används för en försiktig Conventional Commit-ämnesrad; verktyget försöker inte dra slutsatser om implementationen från källkoden. Det fungerar utan nätverk och kräver inte Claude Code. Vill du ha ett AI-genererat meddelande installerar och loggar du in i Claude Code och väljer det uttryckligen med `--ai`. Då skickas diffen till den lokala processen `claude` via standard input och omfattas av det CLI:ts konfiguration och villkor för datahantering. **Granska diffen innan du använder `--ai` om den kan innehålla hemligheter eller känsliga uppgifter.**

Du kan också ange meddelandet själv:

```sh
gh kamikaze --message "fix(auth): reject expired refresh tokens"
```

Meddelandet måste följa Conventional Commits. Ämnesraden får vara högst 72 tecken och raderna i brödtexten högst 100.
