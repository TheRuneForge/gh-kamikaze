# Installera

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
