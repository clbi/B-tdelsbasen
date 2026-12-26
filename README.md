# Båtdelsbasen

Reservdelsregister för en båtfirma, med en Windowsklient, ett API i Go, en Postgres-databas och en webbkatalog. Etapperna finns som [ärenden](https://github.com/clbi/B-tdelsbasen/issues), och orden som används förklaras i [CONTEXT.md](CONTEXT.md).

## Köra API:t

Kräver Go och Postgres. Databasens tabeller skapas vid start.

```sh
export DATABASE_URL=postgres://användare:lösenord@localhost:5432/batdelar
go run ./cmd/api adduser -username anna -name "Anna Ek"
go run ./cmd/api
```

API:t lyssnar på `127.0.0.1:8080`. Sätt `LISTEN_ADDR` för en annan adress.

## Köra testerna

Varje test skapar och tar bort ett eget schema i databasen.

```sh
TEST_DATABASE_URL=postgres://användare:lösenord@localhost:5432/batdelar_test go test ./...
```

Utan `TEST_DATABASE_URL` hoppas databastesterna över.
