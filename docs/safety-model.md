# Säkerhetsmodell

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
