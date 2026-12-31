# Handbok för Båtdelsbasen

Allt programmet kan, steg för steg. Vill du bara se vad det är? Börja på [förstasidan](../README.md).

![Sökning på impeller. Det finns åtta: tre i servicebussen och fem i lådhurtsen.](bilder/sok.png)

## Så funkar det

Tänk dig en pärm med ett blad för varje del. Skillnaden är att pärmen räknar åt dig, och att alla kan ha den uppslagen samtidigt.

### 1. Ge hyllorna namn

Varje plats får en kort kod, till exempel `A1`. Skriv samma kod på en lapp på hyllan. Bussen kan också vara en plats. En plats som är tom kan du ta bort.

![Lista med lagerplatser, från hyllan vid dörren till servicebussen.](bilder/lagerplatser.png)

### 2. Lägg upp delarna

Tryck på **Ny artikel** och fyll i nummer och namn. Resten kan du fylla i när du har tid.

![Lista med reservdelar, antal i lager och pris.](bilder/register.png)

### 3. Ändra antalet när du tar en del

Klicka på delen och välj en av fyra knappar:

| Knapp | När du använder den |
| --- | --- |
| **Lägg till** | Det har kommit en leverans. |
| **Minska antal** | En del är såld eller slängd. |
| **Flytta** | Delen byter plats, till exempel från hyllan till bussen. |
| **Räkna** | Du har räknat på hyllan och vill rätta antalet. |

<img src="bilder/minska-antal.png" width="430" alt="Minska antalet impellrar i servicebussen. Såld är valt och priset är ifyllt.">

När du minskar antalet väljer du **Såld** eller **Slängd**. Priset fylls i av sig självt, och du kan ändra det om kunden fick rabatt. Har du använt delen i ett jobb åt en kund väljer du Såld.

Du kan inte minska med fler än det finns. Då säger programmet till.

Ska ni inte ha delen mer? Tryck på **Ta bort artikeln** längre ner på artikeln. Den försvinner från listan och webben, men det ni har sålt är kvar i statistiken. Ångrar du dig finns den under **Visa borttagna artiklar** längst ner i listan.

#### Sälj flera delar som en sats

En servicesats kan till exempel bestå av en impeller och tre tändstift. Lägg upp satsen som en ny artikel med eget nummer och pris. Tryck sedan på **Gör till en sats** och sök upp delarna som ingår.

Du räknar aldrig satser själv. Programmet ser hur många delarna räcker till. När du trycker på **Sälj sats** minskar antalet på varje del, och du ser vilken hylla de ska tas från.

<img src="bilder/sats.png" width="430" alt="En servicesats som räcker till tre, med formuläret för att sälja en och delarna som ingår.">

En del kan ingå i flera satser, men en sats kan inte ingå i en annan sats.

### 4. Se vart delarna tog vägen

Under **Historik** ser du vem som tog vad, när och varför. Anledningen är frivillig att skriva.

<img src="bilder/historik.png" width="430" alt="Historik för en impeller där antal har lagts till, minskats och flyttats.">

### 5. Sätt pris och välj vad kunderna ska få se

Kryssa i **Syns på webben** på de delar som ska visas på hemsidan. Delen måste ha ett pris först. Lägg gärna till en bild. På telefonen trycker du på **Ta foto** på artikeln, och på datorn på **Lägg till bild**.

Kunden ser bild, namn, nummer, märke, beskrivning, pris och om delen finns i lager. Inköpspris, hylla och antal visas aldrig.

<img src="bilder/katalog-mobil.png" width="260" alt="Katalogen på en telefon, med sökruta och bilder på delarna.">

<img src="bilder/pris.png" width="430" alt="Pris, inköpspris och krysset Syns på webben.">

### 6. Svara kunderna

Kunden kan skicka en förfrågan om en del. Den hamnar under **Förfrågningar**, och siffran i menyn visar hur många som är nya. Ring eller mejla kunden och tryck på **Markera besvarad**, så vet kollegorna att det är gjort.

<img src="bilder/forfragningar.png" width="260" alt="Två förfrågningar från kunder, med fråga och telefonnummer eller mejladress.">

Vill ni få ett mejl när det kommer en förfrågan? Ställ in det under **Inställningar**, **Mejl**. Där trycker du också på **Skicka provmejl** för att se att det fungerar.

Vill du ha hjälp med svaren? [Koppla Claude eller ChatGPT](ai-assistenter.md), så skriver den förslag som du läser igenom och skickar själv.

Inget reserveras och kunden betalar inget på webben.

### 7. Ta med listan till Excel

Tryck på **Exportera till Excel** ovanför listan. Du får en fil med alla delar, deras priser, lådor och antal. Ligger en del på två ställen får den två rader. Den är bra när du ska skriva ut en inventeringslista eller skicka något till bokföringen. Inköpspriserna är med, så tänk på vem du skickar den till.

Det du ändrar i filen ändras inte i registret förrän du läser in den igen, se nedan.

#### Läs in en lista från Excel

Har du redan delarna i en Excelfil slipper du skriva av den. Välj **Inställningar**, **Importera från Excel** och sedan filen. Den ska ha rubrikerna Artikelnummer, Benämning, Pris, Låda och Antal.

Du får först se vad som händer: vilka delar som är nya, vilka som redan finns och vilka rader som måste rättas. Inget sparas förrän du trycker på **Importera**. Delar som redan finns ändras bara om du kryssar i det.

![Förhandsvisning av en import med nya artiklar och en rad som måste rättas.](bilder/importera.png)

### 8. Se vad ni har sålt för

Under **Statistik** ser du vad lagret är värt och vad ni har sålt för, månad för månad. Du ser också vad som har slängts. Delar utan pris kan inte räknas med i summorna, så sidan talar om hur många de är.

![Statistik med lagervärde, försäljning per månad och de senaste försäljningarna.](bilder/statistik.png)

Försäljningarna räknas från det att funktionen kom. Äldre uttag är inte med.

### Osäker? Tryck på frågetecknet

Bredvid det som kan vara oklart sitter ett **?**. Håll musen över det eller tryck på det, så får du en kort förklaring. Håller du musen över en knapp ser du vad den gör.

<img src="bilder/tooltip.png" width="430" alt="Förklaring till knappen Räkna: det du skriver ersätter det gamla antalet på platsen.">

## Ta med det i fickan

Registret finns också i webbläsaren, på telefon, surfplatta eller dator. Du kan söka, ändra antal och fota delar medan du står vid hyllan. Du loggar in med ansikte, fingeravtryck eller PIN-kod även där.

<img src="bilder/mobil-lista.png" width="260" alt="Listan med delar på en telefon, med antal och pris."> <img src="bilder/mobil-lagg-till.png" width="260" alt="Lägg till fem impellrar på en telefon.">

Telefonen behöver en egen länk första gången. Tryck på **Länk till ny enhet** vid ditt namn under **Inställningar**, **Personal** och öppna länken på telefonen.

## Kom igång

Följ [installationsanvisningen](installation.md), steg för steg med bilder. Det tar ungefär fem minuter per dator.

## Vanliga frågor

**Måste jag komma ihåg ett lösenord?**
Nej. Du loggar in med ansikte, fingeravtryck eller PIN-kod, ungefär som när du låser upp telefonen.

**Hur får en ny kollega tillgång?**
Lägg till personen under **Inställningar**, **Personal** och skicka länken du får. Den fungerar en gång, inom 24 timmar.

**Vad händer om någon tappar bort sin dator eller telefon?**
Tryck på **Tappad enhet** vid personens namn. Då loggas alla personens enheter ut, och du får en ny länk att skicka.

**Vad händer om registret försvinner?**
Då behövs en backup. Gå till **Inställningar**, **Backup**, sätt i ett USB-minne och tryck på **Spara backup**. Låt minnet sitta i, så sparar programmet sedan en ny backup varje dag som det är igång. Det är den enda kopian, så byt gärna mellan två minnen och förvara det ena någon annanstans. Under **Läs tillbaka en backup** får du registret som det var när kopian gjordes. Det går att ångra.

**Behöver jag internet?**
Ja. Alla delar samma register, och det ligger på en server.

**Vad behöver jag för dator?**
En vanlig dator med Windows 10 eller 11. På telefon, surfplatta och andra datorer använder du webbläsaren. Backup till USB-minne kräver Windowsprogrammet.

**Måste jag uppdatera programmet?**
Nej, det sköter sig självt. Varje gång programmet startar letar det efter en ny version och installerar den.

---

Delarna, märkena, kunderna och priserna på bilderna är påhittade.
