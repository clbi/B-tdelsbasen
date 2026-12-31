# Koppla ChatGPT eller Claude till registret

Koppla din AI-assistent, så kan du fråga den i vanlig text:

- *Har vi någon impeller till en Tohatsu 9.8, och var ligger den?*
- *Föreslå svar på de nya förfrågningarna i Båtdelsbasen.*

Det tar några minuter. Var och en i personalen kopplar sin egen assistent.

## Vad assistenten får göra

| Den kan | Den kan inte |
| --- | --- |
| Söka artiklar och se pris, antal och lagerplats | Ändra artiklar, priser eller antal |
| Läsa nya förfrågningar | Skicka något till kunden |
| Spara förslag på svar i registret | Se inköpspriser |

Assistenten får inte veta kundens namn, telefonnummer eller mejladress. Har kunden skrivit det i själva frågan ser den det.

> **Bra att veta:** det assistenten läser skickas till företaget bakom den, OpenAI för ChatGPT och Anthropic för Claude. Det gäller även kundernas frågor.

## Innan du börjar

Sätt dig vid en dator där du brukar logga in i registret. Då är allt förberett.

## Koppla ChatGPT

Du gör det här en gång. Det tar ungefär fem minuter. Du behöver ett ChatGPT-konto som ni betalar för, helst **Business**. Gratiskontot räcker inte.

**1. Kopiera adressen till registret**

Öppna registret, välj **Inställningar** och sedan **Claude och ChatGPT**. Tryck på **Kopiera**.

**2. Öppna ChatGPT**

Gå till [chatgpt.com](https://chatgpt.com) i webbläsaren på samma dator och logga in. Det går inte i telefonen.

**3. Lägg till registret**

1. Tryck på **Plugins** i menyn.
2. Tryck på **+** och välj **Add custom MCP server**.
3. Skriv `Båtdelsbasen` i rutan för namn.
4. Klistra in adressen i rutan under **Connection**. Högerklicka i rutan och välj **Klistra in**.
5. Ska du välja hur man loggar in väljer du **OAuth**. Det betyder bara att du loggar in som du brukar.
6. Kryssa i rutan **I understand and want to continue**.
7. Tryck på **Create as a plugin**.

Finns det fler rutor låter du dem vara som de är.

**4. Säg ja**

1. Tryck på **Install** och sedan **Connect**, om knapparna visas.
2. Nu öppnas en sida från registret. Tryck på **Godkänn med passkey**.
3. Gör precis som när du loggar in i registret: ansikte, fingeravtryck eller PIN-kod.

<img src="bilder/ai-godkann.png" width="300" alt="Sidan där du godkänner, med knappen Godkänn med passkey. På bilden står det Claude, men hos dig står det ChatGPT.">

På bilden står det Claude. Hos dig står det ChatGPT.

**5. Prova**

Börja en ny chatt. Skriv **@** och välj **Båtdelsbasen**. Skriv sedan:

> Vilka impellrar har vi hemma?

Får du svar från registret är det klart.

### Om det inte går

- **Du hittar inte Plugins eller Add custom MCP server.** Då har ditt konto inte funktionen, eller så måste den som sköter ert ChatGPT-konto göra steg 3. Visa personen den här sidan.
- **Det ser annorlunda ut.** ChatGPT flyttar ofta om i sina menyer. OpenAI har en [egen hjälpsida](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) på engelska.
- **ChatGPT kan söka men inte spara svar i registret.** Så kan det vara med ett Pro-konto. Kopiera svaret från chatten i stället.

## Koppla Claude

Det fungerar även med ett gratiskonto, som får ha en egen koppling.

1. Öppna registret, välj **Inställningar** och **Claude och ChatGPT**. Tryck på **Kopiera**.
2. Öppna [claude.ai/customize/connectors](https://claude.ai/customize/connectors).
3. Välj **Add custom connector**. Den kan ligga under ett **+**.
4. Skriv `Båtdelsbasen` som namn och klistra in adressen.
5. Frågar den om inloggning väljer du **Sign in now**. Frågar den om **OAuth client** väljer du **Register automatically**. Lämna övriga rutor tomma.
6. Tryck på **Add**, och sedan **Connect** om den knappen visas.
7. En sida från registret öppnas. Tryck på **Godkänn med passkey**, och gör som när du loggar in i registret.

Sedan fungerar det även i Claudes app i telefonen och på datorn.

Har firman ett Team- eller Enterprise-konto lägger ägaren först till adressen under **Organization settings**, **Connectors**. Sedan trycker var och en på **Connect**.

## Godkänn bara det du själv har startat

Öppnas sidan **Godkänn med passkey** utan att du håller på att koppla, eller får du en länk dit av någon, stänger du den.

## Svara på förfrågningar

1. Skriv till assistenten: *Föreslå svar på de nya förfrågningarna i Båtdelsbasen.* Den kan fråga om lov innan den sparar.
2. Öppna **Förfrågningar** i registret. Förslaget står under kundens fråga, med kundens namn ifyllt.
3. **Läs igenom det.** Assistenten kan ha fel, särskilt om vad som passar vilken motor. Ändra det du vill.
4. Tryck på **Öppna i mejlen** eller **Kopiera svaret**, och skicka det själv.
5. Tryck på **Markera besvarad**.

<img src="bilder/ai-forslag.png" width="300" alt="En förfrågan med ett förslag på svar och knappen Kopiera svaret.">

Det du ändrar i rutan sparas inte i registret.

## Koppla från

Öppna **Inställningar**, **Claude och ChatGPT** i registret och tryck på **Koppla från**. Det gäller direkt. En koppling som inte har använts på 30 dagar upphör av sig själv. Trycker någon på **Tappad enhet** för dig under **Personal** försvinner även dina kopplingar.

## Om något krånglar

| Det här händer | Gör så här |
| --- | --- |
| Assistenten når inte adressen | Kontrollera att hela adressen är med, även `/stmarin/mcp`. |
| Det går inte att godkänna | Prova på datorn där du brukar logga in i registret. Be en kollega om en länk under **Inställningar**, **Personal**. |
| **Servern behöver uppdateras innan det här fungerar** | Programmet på datorn är nyare än servern. Prata med den som sköter servern. |
| Assistenten svarar utan att titta i registret | Skriv *i Båtdelsbasen* i frågan. I Claude kontrollerar du att den är påslagen under **+**, **Connectors**. |
| Den slutade fungera efter ett tag | Koppla från den på båda ställena och koppla igen. |
