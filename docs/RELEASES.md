# Release- och byggunderlag

Varje körning i GitHub Actions registrerar miljön som användes för att testa eller bygga projektet.

## CI-körningar

CI-workflowet skapar `release-environment.txt` och laddar upp den som artefakten `environment-record`. CI-artefakter sparas i 14 dagar så att en enskild körning kan undersökas på kort sikt.

## Publicerade releaser

När en `v*`-tagg pushas registrerar release-workflowet miljön innan tillägget kompileras. Det bifogar `release-environment.txt` till GitHub-releasen tillsammans med de förkompilerade binärerna.

Underlaget innehåller:

- UTC-tidsstämpel, repository, fullständig commit-SHA, ref samt identifierare för workflow och körning
- operativsystem, arkitektur och avbildsidentifierare för GitHubs runner när de finns tillgängliga
- uppgifter om operativsystemets utgåva och kärna
- versioner av relevanta verktyg på runnern
- en förteckning över installerade Debian-paket och antalet paket

Underlaget registrerar miljön som faktiskt användes i stället för att låsa runner-avbilden eller varje förinstallerad verktygsversion i workflow-konfigurationen. GitHubs runner-avbilder ändras med tiden, så underlaget förbättrar spårbarheten men garanterar inte i sig ett bit för bit reproducerbart bygge.

Rapporten innehåller bara metadata om miljön. Den skriver inte ut miljövariabler eller GitHub-hemligheter.
