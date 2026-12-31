# Backup

Personalen sparar en kopia av registret på ett USB-minne under **Inställningar**, **Backup** i Windowsklienten. Servern tar ingen egen backup, så USB-minnet är den enda kopian.

## Så fungerar det

1. Klienten hämtar kopian från `GET /api/backup`. Den visar registret som det var i ett och samma ögonblick.
2. Klienten kontrollerar att kopian är hel, sparar den på minnet och läser den igen för att se att den blev rätt.

Sitter minnet i sparar klienten sedan en ny kopia varje dag som den är igång och någon är inloggad. Det gäller bara minnen som redan har en backup, så andra minnen lämnas i fred. Gamla kopior tas inte bort. Klienten varnar om en automatisk backup misslyckas eller om datorns senaste backup är sju dagar gammal.

Kopian är en zip-fil med en CSV-fil per tabell. Artiklarnas bilder är med, så filen växer med ungefär 0,1 MB per bild. API:t tar emot högst 200 MB vid återläsning, och en proxy framför kan ha en lägre gräns. Den är inte krypterad och innehåller inköpspriser, personalens namn och kunders namn, kontaktuppgifter och frågor. Passkeys, inloggningar, engångslänkar, kopplingar till AI-assistenter och mejlinställningarna med nyckeln till Resend är inte med, så ett borttappat minne ger ingen tillgång till registret eller mejlen, och en gammal kopia släpper inte in en enhet som har stängts ute.

Registret tar bort avslutade förfrågningar efter 90 dagar, men de ligger kvar i gamla kopior. Radera gamla kopior från minnena då och då, särskilt om en kund ber om att bli borttagen. En återläsning byter ut även förfrågningarna, så de som har kommit in efter kopian försvinner. Kopior från innan förfrågningarna togs med lämnar dem orörda.

Klienten hittar minnen som Windows räknar som flyttbara. Externa hårddiskar visas oftast inte.

En ny tabell i databasen måste skrivas in i `internal/store/backup.go`, antingen som en del av backupen eller som undantagen. Annars går testerna inte igenom.

Webbversionen kan inte se USB-minnen eller spara av sig själv. Där finns i stället **Hämta backup**, som laddar ner samma fil. Den påverkar inte klientens påminnelser.

## Läsa tillbaka

Personalen läser tillbaka en kopia i Windowsklienten under **Inställningar**, **Backup**, **Välj en backup**. Klienten sparar först registret som det är på samma minne, så att det går att ångra. Sedan skickar den kopian till `POST /api/restore`, som byter ut allt eller inget.

Konton tas aldrig bort eller ändras av en återläsning, så alla som kan logga in kan det även efteråt. Konton som bara finns i kopian läggs till utan passkey och matchas på kortnamn. Databasanvändaren måste få skapa scheman i databasen, eftersom kopian först läses in i ett tillfälligt schema.

Har servern gått sönder startar du en ny med en tom databas, skapar ett konto med `api adduser` och läser tillbaka från klienten. Använd samma kortnamn som förut.

Det går också att göra direkt på servern. Det kräver en tom databas och skriver aldrig över ett register.

```sh
export DATABASE_URL=postgres://användare:lösenord@localhost:5432/ny_databas
export PUBLIC_URL=https://register.example.se
go run ./cmd/api restore -file "Batdelsbasen 2026-12-26 14.05.00.zip"
go run ./cmd/api invite -username anna
```

Den sista raden ger en länk där Anna skapar en ny passkey. Sedan kan Anna bjuda in de andra under **Inställningar**, **Personal**. En kopia från en äldre version av programmet går också att läsa tillbaka.
