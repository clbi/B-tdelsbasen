# Koppla Claude eller ChatGPT till registret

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

> **Bra att veta:** det assistenten läser skickas till företaget bakom den, Anthropic för Claude och OpenAI för ChatGPT. Det gäller även kundernas frågor.

## Innan du börjar

- Du behöver ha en passkey till registret på enheten du använder. Fungerar inloggningen på registret i webbläsaren så är det klart.
- Öppna registret, välj **Inställningar** och **Claude och ChatGPT**. Tryck på **Kopiera**. Adressen är `https://sm.tootit.se/stmarin/mcp`.

## Koppla Claude

Det fungerar även med ett gratiskonto, som får ha en egen koppling.

1. Öppna [claude.ai/customize/connectors](https://claude.ai/customize/connectors).
2. Välj **Add custom connector**. Den kan ligga under ett **+**.
3. Skriv `Båtdelsbasen` som namn och klistra in adressen.
4. Frågar den om inloggning väljer du **Sign in now**. Frågar den om **OAuth client** väljer du **Register automatically**. Lämna övriga rutor tomma.
5. Tryck på **Add**, och sedan **Connect** om den knappen visas.
6. En sida från registret öppnas. Tryck på **Godkänn med passkey**.

Sedan fungerar det även i Claudes app i telefonen och på datorn.

Har firman ett Team- eller Enterprise-konto lägger ägaren först till adressen under **Organization settings**, **Connectors**. Sedan trycker var och en på **Connect**.

## Koppla ChatGPT

Det görs på [chatgpt.com](https://chatgpt.com) i webbläsaren på en dator, inte i telefonen. Det kräver ett betalt konto. OpenAI:s egna sidor är inte överens om vilka, och de ändrar ofta menyerna. Säkrast är **Business**, där en administratör lägger till kopplingen. Med **Pro** kan ChatGPT söka och läsa, men kanske inte spara förslagen i registret. Då kopierar du svaret från chatten.

1. Välj **Plugins** i menyn, tryck på **+** och välj **Add custom MCP server**.
2. Skriv `Båtdelsbasen` som namn och klistra in adressen under **Connection**.
3. Välj **OAuth** som inloggning. Lämna övriga rutor tomma. Frågar den hur den ska registrera sig väljer du **DCR**.
4. Kryssa i att du förstår varningen och välj **Create as a plugin**.
5. Installera den och tryck på **Connect**. En sida från registret öppnas. Tryck på **Godkänn med passkey**.
6. Börja en ny chatt, skriv **@** och välj **Båtdelsbasen**.

Saknas **Add custom MCP server** har kontot inte funktionen, eller så har administratören stängt av den. OpenAI beskriver det i [sin hjälp](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt).

## Godkänn i registret

<img src="bilder/ai-godkann.png" width="300" alt="Sidan där du godkänner Claude, med knappen Godkänn med passkey.">

Godkänn bara om du själv nyss började koppla. Får du en länk hit av någon annan stänger du sidan.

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
| Din passkey godkänns inte | Du är kanske på en enhet utan passkey. Be en kollega om en länk under **Inställningar**, **Personal**. |
| **Servern behöver uppdateras innan det här fungerar** | Programmet på datorn är nyare än servern. Prata med den som sköter servern. |
| Assistenten svarar utan att titta i registret | Skriv *i Båtdelsbasen* i frågan. I Claude kontrollerar du att den är påslagen under **+**, **Connectors**. |
| Den slutade fungera efter ett tag | Koppla från den på båda ställena och koppla igen. |
