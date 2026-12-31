# För utvecklare

Båtdelsbasen har en Windowsklient, ett API i Go, en Postgres-databas och en webbkatalog för kunderna. Etapperna finns som [ärenden](https://github.com/clbi/B-tdelsbasen/issues), och orden som används förklaras i [CONTEXT.md](../CONTEXT.md).

## Köra API:t

Kräver Go och Postgres. Databasens tabeller skapas vid start.

```sh
export DATABASE_URL=postgres://användare:lösenord@localhost:5432/batdelar
go run ./cmd/api adduser -username anna -name "Anna Ek"
go run ./cmd/api
```

`adduser` skriver ut en länk där personen skapar sin passkey. Länken fungerar en gång, inom 24 timmar. `go run ./cmd/api invite -username anna` ger en ny länk för en till enhet. Lägg till `-reset` om en enhet är borttappad, så slutar allt gammalt att gälla.

API:t lyssnar på `127.0.0.1:8080`. Sätt `LISTEN_ADDR` för en annan adress.

`PUBLIC_URL` är adressen som personalen når API:t på, till exempel `https://register.example.se`. Utan den används `http://localhost:8080`. Passkeys gäller bara för den domän de skapades på, så bestäm adressen innan personalen skapar sina.

## Logga in från Windowsklienten

Passkeys hör till en webbadress, så klienten loggar in genom webbläsaren:

1. Klienten börjar lyssna på en ledig port på `127.0.0.1` och skapar ett slumpat `code_verifier` och `state` (PKCE, RFC 7636).
2. Den öppnar `PUBLIC_URL/login?port=…&state=…&code_challenge=…` i webbläsaren. `code_challenge` är SHA-256 av `code_verifier` i base64url.
3. Efter inloggningen skickas webbläsaren till `http://127.0.0.1:PORT/callback?code=…&state=…`. Klienten kontrollerar `state`.
4. Klienten skickar `code` och `code_verifier` till `POST /api/sessions` och får en token tillbaka.

Inloggningen gäller i 30 dagar från senaste användningen, även i webbversionen. Den förlängs högst en gång per dygn. Tiden står i `SessionLifetime` i `internal/store/users.go`.

## Köra testerna

Varje test skapar och tar bort ett eget schema i databasen.

```sh
TEST_DATABASE_URL=postgres://användare:lösenord@localhost:5432/batdelar_test go test ./...
```

Utan `TEST_DATABASE_URL` hoppas databastesterna över.

## Windowsklienten

Klienten ligger i `client/` och är byggd med Wails 3, Go och React. Färger, typsnitt och knappar i `ui/theme.css` delas med webbkatalogen.

GitHub bygger installationsprogrammet vid varje pull request och merge. Det finns under **Actions**, **Client**, som filen `windows`. [Installation](installation.md) är anvisningen för personalen.

### Nya versioner

En merge till `main` som ändrar `client/` eller `ui/` blir en [release](https://github.com/clbi/B-tdelsbasen/releases) när testerna har gått igenom. Klienterna letar efter den när de startar och installerar den direkt. En klient som redan är igång hämtar den inom en timme och byter till den när den stängs. API:t måste därför klara både den nya klienten och den förra.

- Klienterna läser releaserna utan inloggning. Görs repot privat slutar uppdateringarna att fungera.
- Klienten kontrollerar filen mot `SHA256SUMS` i samma release. Det skyddar mot trasiga filer, men inte mot någon som kan skriva till repot.
- Drar du tillbaka en trasig version räcker det inte att ta bort releasen. Merga en rättning, så att det blir en högre version.

Så här utvecklar du klienten på vilken dator som helst. Den visas då i webbläsaren, och inloggningslänken skrivs ut i terminalen.

```sh
cd client/frontend && npm ci && npm run build
cd .. && API_URL=http://localhost:8080 go run .
```

`client/e2e/flow.mjs` provar hela flödet mot ett riktigt API och en tom databas i `DATABASE_URL`. `client/e2e/windows.mjs` provar programmet på Windows.

## Webbversionen

Samma gränssnitt körs i webbläsaren under `PUBLIC_URL/stmarin/`, anpassat för mobil. API:t serverar det, så inget mer behöver startas. Filerna byggs in i programmet, så bygg gränssnittet före API:t:

```sh
cd client/frontend && npm ci && npm run build:web
cd ../../catalogue && npm ci && npm run build
cd .. && go build -o bin/api ./cmd/api
```

Allt webbversionen behöver ligger under `/stmarin`, även API-anropen (`/stmarin/api/…`) och engångslänkarna. En proxy framför måste släppa igenom det. Windowsklienten använder dessutom `/login`, `/auth.js`, `/auth.css`, `/healthz` och `/api/`. Sökvägen står i `auth.WebPath` i Go, i `client/frontend/vite.config.ts` och i `internal/httpapi/web/register.html`.

Inloggningen sker med passkey direkt på sidan. Sessionen ligger i en kaka som skript inte kan läsa och som bara skickas till `/stmarin`. Anrop som andra webbplatser startar nekas.

I gränssnittets kod är `WEB` i `api.ts` sann i webbversionen. Regler för små skärmar ligger sist i `app.css`. `client/e2e/web.mjs` provar hela flödet i mobilstorlek mot en tom databas i `DATABASE_URL`.

## Webbkatalogen

Kunderna ser delarna direkt på `PUBLIC_URL`, utan inloggning. Koden ligger i `catalogue/` och byggs in i API:t på samma sätt som webbversionen, se ovan. En artikel har adressen `/12`, där 12 är dess id. En proxy framför måste släppa igenom `/`, `/` följt av ett tal, `/assets/` och `/delar/`. Katalogen låg först under `/delar/`, så de adresserna leder vidare.

Katalogen har egna API-anrop under `/delar/api/`. De lämnar bara ut det som står i `CatalogueArticle` i `internal/store/catalogue.go`, och bara för artiklar som syns på webben. Telefon och mejl till firman står i `catalogue/src/firm.ts`.

En artikel kan ha en bild. Gränssnittet gör den till en JPEG på högst 1000 pixlar innan den skickas, och API:t tar emot högst 500 kB. Bilderna ligger i databasen och följer med i backupen.

### Förfrågningar

Kunden skickar en förfrågan från artikelns sida. Den sparas i databasen och visas under **Förfrågningar** i registret. API:t tar emot högst 30 i timmen sammanlagt, så att en översvämning inte når personalen. Avslutade förfrågningar tas bort efter 90 dagar.

API:t mejlar också firman om varje ny förfrågan, om det är inställt. Misslyckas det görs ett nytt försök varje minut i tre dagar.

Personalen ställer in det under **Inställningar**, **Mejl** i registret, med en API-nyckel från [Resend](https://resend.com/docs/send-with-smtp). Servern loggar in hos Resend med nyckeln innan den sparas, och den gäller direkt. Den ligger okrypterad i tabellen `mail_settings`, lämnas aldrig ut av API:t och är inte med i backupen. En återläsning rör den inte. Servern måste nå `smtp.resend.com` på port 465 eller 2465.

En annan mejltjänst ställs in på servern. Det som är sparat i registret går före.

| Variabel | Exempel |
| --- | --- |
| `SMTP_ADDR` | `smtp.example.se:587` (STARTTLS), eller port 465 eller 2465 (TLS från början) |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | Kontot som skickar. Lösenordet skickas aldrig okrypterat. |
| `MAIL_FROM` | `Båtdelsbasen <register@example.se>` |
| `MAIL_TO` | Firmans adress |

Med Resend är `SMTP_ADDR` `smtp.resend.com:465` och `SMTP_USERNAME` `resend`. Lösenordet är API-nyckeln, som bara behöver få skicka. Avsändarens domän måste vara verifierad hos Resend, var den än ställs in.

## Claude och ChatGPT

[Koppla ChatGPT eller Claude](ai-assistenter.md) är anvisningen för personalen.

Assistenterna når registret med [MCP](https://modelcontextprotocol.io) på `PUBLIC_URL/stmarin/mcp`. Verktygen ligger i `internal/assistant/`: `search_articles`, `get_article`, `list_new_inquiries` och `save_reply_draft`. Det de svarar lämnar servern och går till Anthropic eller OpenAI, så inköpspriser och kundernas namn och kontaktuppgifter är inte med. Assistenten skriver `{namn}` i sitt förslag, och API:t byter ut det när personalen läser det.

Inloggningen är OAuth 2.1 med PKCE (`internal/auth/apps.go`, `internal/httpapi/assistants.go`):

1. Assistenten hittar adresserna i `/.well-known/oauth-protected-resource/stmarin/mcp` och `/.well-known/oauth-authorization-server`.
2. Den registrerar sig på `/stmarin/oauth/register`. Bara Claudes och ChatGPT:s egna adresser godtas, så en påhittad länk kan inte skicka en kod någon annanstans. Inget sparas.
3. Personen godkänner med sin passkey på `/stmarin/oauth/authorize`.
4. Assistenten byter koden mot en token på `/stmarin/oauth/token`. Den gäller i en timme och fungerar bara för MCP, inte för resten av API:t. Kopplingen upphör efter 30 dagar utan användning.

En proxy framför måste släppa igenom `/.well-known/oauth-protected-resource/`, `/.well-known/oauth-authorization-server` och det under `/stmarin/`. Anropen kommer från Anthropics och OpenAI:s servrar, inte från personalens datorer. Anthropic använder [160.79.104.0/21](https://platform.claude.com/docs/en/api/ip-addresses).

Assistenter kan inte nå `http://localhost`, så testerna i `internal/httpapi/assistants_test.go` och `client/e2e/web.mjs` spelar assistentens roll.

## Backup

Se [Backup](backup.md) för hur kopian på USB-minnet fungerar och hur den läses tillbaka.
