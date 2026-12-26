# Backup

Personalen sparar en kopia av registret på ett USB-minne under **Backup** i Windowsklienten. Servern tar ingen egen backup, så USB-minnet är den enda kopian.

## Så fungerar det

1. Klienten hämtar kopian från `GET /api/backup`. Den visar registret som det var i ett och samma ögonblick.
2. Klienten kontrollerar att kopian är hel, sparar den på minnet och läser den igen för att se att den blev rätt.

Sitter minnet i sparar klienten sedan en ny kopia varje dag som den är igång och någon är inloggad. Det gäller bara minnen som redan har en backup, så andra minnen lämnas i fred. Gamla kopior tas inte bort. Klienten varnar om en automatisk backup misslyckas eller om datorns senaste backup är sju dagar gammal.

Kopian är en zip-fil med en CSV-fil per tabell. Den är inte krypterad och innehåller inköpspriser och personalens namn. Passkeys, inloggningar och engångslänkar är inte med, så ett borttappat minne ger ingen tillgång till registret, och en gammal kopia släpper inte in en enhet som har stängts ute.

Klienten hittar minnen som Windows räknar som flyttbara. Externa hårddiskar visas oftast inte.

En ny tabell i databasen måste skrivas in i `internal/store/backup.go`, antingen som en del av backupen eller som undantagen. Annars går testerna inte igenom.

Webbversionen kan inte se USB-minnen eller spara av sig själv. Där finns i stället **Hämta backup**, som laddar ner samma fil. Den påverkar inte klientens påminnelser.

## Läsa tillbaka

Återläsningen kräver en tom databas och skriver aldrig över ett register.

```sh
export DATABASE_URL=postgres://användare:lösenord@localhost:5432/ny_databas
export PUBLIC_URL=https://register.example.se
go run ./cmd/api restore -file "Batdelsbasen 2026-12-26 14.05.00.zip"
go run ./cmd/api invite -username anna
```

Den sista raden ger en länk där Anna skapar en ny passkey. Sedan kan Anna bjuda in de andra under **Personal**. En kopia från en äldre version av programmet går också att läsa tillbaka.
