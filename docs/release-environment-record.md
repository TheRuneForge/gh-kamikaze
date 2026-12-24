# Underlag om releasemiljön

Varje CI-körning laddar upp artefakten `environment-record` med runner-avbild, operativsystem, verktygsversioner, Git-commit och en förteckning över installerade Debian-paket. Releaseworkflowet bifogar samma fil `release-environment.txt` till varje publicerad GitHub-release. Mer om innehåll och lagringstid finns i [Release- och byggunderlag](RELEASES.md).
