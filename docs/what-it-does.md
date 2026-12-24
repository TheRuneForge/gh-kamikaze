# Vad det gör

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
