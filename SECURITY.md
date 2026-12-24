# Säkerhetspolicy

## Versioner som får säkerhetsrättningar

Det finns ingen release ännu. Säkerhetsrättningar görs på `main`. När releaser
finns får endast den senaste releasen säkerhetsrättningar.

## Rapportera en sårbarhet

Rapportera sårbarheter privat. Öppna inte en publik issue, pull request eller
diskussion om sårbarheten.

1. Gå till [repositoryt](https://github.com/TheRuneForge/gh-kamikaze).
2. Öppna fliken **Security and quality**. Syns den inte finns den i
   rullgardinsmenyn.
3. Klicka på **Report a vulnerability**.
4. Fyll i formuläret och klicka på **Submit report**.

Du behöver ett GitHub-konto för att rapportera.

### Ta med i rapporten

- Vilken version eller commit det gäller.
- Vad sårbarheten är och vad den kan leda till.
- Steg för att återskapa den.
- Vilka flaggor och vilken profil du använde.
- Förslag på rättning, om du har något.

Ta aldrig med riktiga tokens, lösenord eller annan känslig information. Byt ut
dem mot exempelvärden, även i loggar och diffar.

## Vad som händer sedan

Rapporten hanteras i det privata ärendet på GitHub. Vi lovar ingen svarstid.
Vänta med att offentliggöra detaljerna tills en rättning har släppts.

## Att tänka på när du använder gh-kamikaze

`gh-kamikaze` kör de lokala programmen `git` och `gh`. Programmet `claude` körs
bara när du anger `--ai`, och då skickas diffen till din lokala Claude Code CLI.
Du ansvarar för att din konfiguration av Claude Code passar innehållet i diffen.

Verktyget arbetar i det aktuella repositoryt och pushar till den valda
Git-remoten. Granska källkoden innan du installerar tillägget. Granska
`git status` och den föreslagna commiten innan du bekräftar.
