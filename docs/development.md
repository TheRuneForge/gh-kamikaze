# Utveckling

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

Workflow-filerna använder avsiktligt läsbara releasetaggar i stället för att upprepa SHA-låsningar i YAML. `.github/workflows/actions.lock` anger de exakta commiterna och transitiva action-beroendena. GitHub räknar uttryckligen en giltig låsfil som att den separata policyn **Require actions to be pinned to a full-length commit SHA** är uppfylld för anslutna workflows; YAML-filerna behöver inga SHA-referenser. Därför går båda policyerna att kombinera utan att botar måste skriva om `uses:`-raderna. Se [GitHubs dokumentation om låsfiler](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles) och [Bidra](https://github.com/TheRuneForge/gh-kamikaze/blob/main/CONTRIBUTING.md).

Låsfilen skapas med det officiella tillägget `gh actions-lock` och skrivs aldrig för hand. CI verifierar den automatiskt.
