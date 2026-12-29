# Installera Båtdelsbasen på en dator

Det tar ungefär fem minuter. Gör det en gång på varje dator. Sedan uppdaterar programmet sig självt.

**Ha det här framme innan du börjar:**

- En dator med Windows 10 eller 11 som är ansluten till internet.
- **Din personliga länk.** En kollega skapar den under **Inställningar**, **Personal** i programmet. Den fungerar en gång, inom 24 timmar.

Du behöver inte vara administratör på datorn.

## 1. Hämta programmet

Klicka här på datorn där programmet ska finnas:

### [⬇ Hämta Båtdelsbasen](https://github.com/clbi/B-tdelsbasen/releases/latest/download/Batdelsbasen-installation.exe)

Filen heter `Batdelsbasen-installation.exe` och hamnar i mappen **Hämtade filer**.

> **Varnar webbläsaren för filen?** Det beror på att få har hämtat den förut. Peka på filen i listan över hämtade filer, klicka på de tre prickarna och välj **Behåll**. Frågar den igen väljer du att behålla filen ändå.

## 2. Öppna filen

Dubbelklicka på `Batdelsbasen-installation.exe`.

**Nu visar Windows troligen en blå ruta där det står "Windows skyddade datorn".** Det är väntat. Windows känner inte igen programmet, eftersom det inte är signerat med ett köpt certifikat. Gör så här:

1. Klicka på **Mer information**. Det är en liten textlänk, inte en knapp.
2. Klicka på **Kör ändå**. Knappen syns först när du har klickat på Mer information.

Gör det bara med filen som du hämtade med länken ovan.

## 3. Vänta tills det är klart

Installationen startar direkt. Låt **Kör Båtdelsbasen** vara ikryssat och klicka på **Slutför**.

Programmet öppnas. Nästa gång startar du det med ikonen **Båtdelsbasen** på skrivbordet.

## 4. Anslut till registret

Adressen `sm.tootit.se` är redan ifylld. Tryck på **Anslut**. Det behövs bara den här gången.

Har du fått en annan adress skriver du den i stället. Byter firman adress senare trycker du på **Byt adress** på inloggningssidan.

<img src="bilder/installera-adress.png" width="500" alt="Rutan med adressen till registret ifylld, med knappen Anslut.">

## 5. Skapa din passkey

En passkey ersätter lösenordet. Du loggar in med ansikte, fingeravtryck eller den PIN-kod som du låser upp datorn med.

1. Öppna din personliga länk i webbläsaren, **på samma dator**.
2. Tryck på **Skapa passkey** och följ det som Windows visar.
3. Vänta tills det står **Klart**. Stäng sedan fliken.

<img src="bilder/installera-passkey.png" width="500" alt="Sidan som din personliga länk öppnar, med knappen Skapa passkey.">

## 6. Logga in

1. Gå tillbaka till Båtdelsbasen och tryck på **Logga in**. Webbläsaren öppnas.
2. Tryck på **Logga in med passkey** och använd ansikte, fingeravtryck eller PIN-kod.
3. När det står **Du är inloggad** går du tillbaka till programmet.

<img src="bilder/installera-inloggning.png" width="500" alt="Inloggningen i programmet, med knappen Logga in.">

**Klart!** Du ser listan med delar.

## Uppdateringar

Du behöver inte göra något. Varje gång programmet startar letar det efter en ny version. Finns det en hämtas den, och programmet öppnas igen av sig självt. Det tar oftast några sekunder. Har du bråttom trycker du på **Fortsätt utan att vänta**.

Kommer det en ny version medan programmet är igång visas en blå rad högst upp. Den versionen installeras när du stänger programmet.

<img src="bilder/ny-version.png" width="700" alt="Raden som säger att en ny version är hämtad, med länken Starta om nu.">

Vill du ha den direkt trycker du på **Starta om nu**. Spara först det du håller på med.

Vilken version du har står på inloggningssidan. Är du redan inloggad pekar du på **Båtdelsbasen** högst upp till vänster.

## Om något krånglar

| Det här händer | Gör så här |
| --- | --- |
| Det finns ingen knapp som heter **Kör ändå** | Klicka på **Mer information** först. |
| **Smart appkontroll** blockerar programmet | Den finns på vissa datorer med Windows 11 och kan inte släppa igenom ett enskilt program. Prata med den som sköter era datorer innan ni stänger av den. Den finns i **Windows-säkerhet**, under **App- och webbläsarkontroll**. |
| **Servern går inte att nå** | Kontrollera att datorn har internet och att adressen är rättstavad. |
| **Länken har redan använts eller är för gammal** | Be en kollega om en ny länk under **Inställningar**, **Personal**. |
| Windows vill inte skapa någon passkey | Datorn behöver en PIN-kod. Skapa en i Windows under **Inställningar**, **Konton**, **Inloggningsalternativ**. Öppna sedan länken igen. |
| Du har fått en ny dator | Installera från steg 1. Be en kollega om en ny länk till dig. |

## Ta bort programmet

Öppna **Inställningar** i Windows, välj **Appar** och leta upp **Båtdelsbasen**. Välj **Avinstallera**. Delarna i registret påverkas inte, för de finns på servern.
