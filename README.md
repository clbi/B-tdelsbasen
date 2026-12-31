<p align="center">
  <img src="docs/bilder/hero.png" alt="Båtdelsbasen. Sluta leta. Börja skruva. Sökning på impeller visar att det finns åtta, tre i servicebussen och fem i lådhurtsen.">
</p>

<p align="center">
  <b><a href="docs/installation.md">Kom igång på fem minuter</a></b>
  &nbsp;·&nbsp;
  <a href="docs/handbok.md">Handbok</a>
  &nbsp;·&nbsp;
  <a href="#vanliga-frågor">Vanliga frågor</a>
</p>

# Båtdelsbasen

Kunden står på bryggan och undrar om du har en impeller hemma. Du skriver "impeller" och svarar direkt: åtta stycken, 349 kronor, tre av dem ligger i bussen.

Båtdelsbasen är reservdelsregistret för båtverkstaden. Det håller reda på delarna, visar dem för kunderna och räknar åt dig.

<table>
  <tr>
    <td width="33%" valign="top"><h3>Hitta delen</h3>Sök på nummer, namn, märke eller vad den passar till.</td>
    <td width="33%" valign="top"><h3>Vet var den ligger</h3>Hyllan, källaren eller servicebussen. Du ser antalet på varje plats.</td>
    <td width="33%" valign="top"><h3>Se vem som tog den</h3>Varje ändring sparas med namn och tid.</td>
  </tr>
</table>

## Med dig till hyllan

Använd telefonen i verkstaden och datorn på kontoret. Alla ser samma lista. Ta en del, tryck på **Minska antal** och skruva vidare. Du kan också fota delen direkt med telefonen.

![Tre telefoner som visar listan med delar, hur man minskar antalet och förfrågningar från kunder.](docs/bilder/mobilen.png)

## Kunderna hittar delarna själva

Kryssa i **Syns på webben**, så hamnar delen i katalogen med bild och pris. Kunden ser om den finns i lager och skickar en fråga om den. Du kan få ett mejl när det kommer en ny.

Vad du gav för delen, hur många du har och var de ligger ser bara ni.

![Webbkatalogen på dator och telefon, med bilder, priser och om delarna finns i lager.](docs/bilder/webben.png)

## Låt AI skriva första utkastet

Koppla Claude eller ChatGPT till registret och be om svar på kundernas frågor. Förslaget läggs under frågan i **Förfrågningar**. Du läser det, ändrar det du vill och skickar det själv. Du kan också fråga rakt av: *Har vi någon impeller till en Tohatsu 9.8, och var ligger den?*

AI:n kan inte ändra något på hyllorna eller skicka något till kunden, och den ser inte vad du gav för delarna.

![Du ber Claude eller ChatGPT om svar på förfrågningarna. Förslaget visas under kundens fråga i registret.](docs/bilder/ai-svar.png)

[Så kopplar du Claude eller ChatGPT](docs/ai-assistenter.md)

## Vet vad lagret är värt

Se vad som ligger på hyllorna i kronor och vad ni har sålt för, månad för månad. Det räknas ut av sig självt när ni säljer.

![Statistik med lagervärde och försäljning per månad.](docs/bilder/siffror.png)

## Och resten sköter sig

- **Har du delarna i Excel?** Läs in listan i stället för att skriva av den. Du får se allt innan något sparas.
- **Säljer du servicesatser?** Lägg ihop delarna till en sats med eget pris. När du säljer satsen minskar antalet på varje del.
- **Glömmer du lösenord?** Det finns inga. Du loggar in med ansikte, fingeravtryck eller PIN-kod.
- **Orolig för att tappa allt?** Låt ett USB-minne sitta i datorn, så sparas en backup varje dag som programmet är igång.
- **Trött på uppdateringar?** Windowsprogrammet uppdaterar sig självt när det startar.

## Så börjar du

1. **[Installera programmet](docs/installation.md).** Det finns en anvisning med bilder.
2. **Ge hyllorna namn**, till exempel `A1`, och skriv samma kod på en lapp på hyllan.
3. **Lägg upp delarna**, eller läs in dem från Excel.

Sedan är det bara att söka. Undrar du över något i programmet trycker du på **?** bredvid. Allt annat står i [handboken](docs/handbok.md).

## Vanliga frågor

**Vad behöver jag?**
En dator med Windows 10 eller 11, och internet. På telefon, surfplatta och andra datorer använder du webbläsaren.

**Kan kunderna betala på webben?**
Nej. De ser delarna och skickar en förfrågan. Sedan gör ni upp som vanligt.

**Vad händer om någon tappar sin telefon?**
Tryck på **Tappad enhet** vid personens namn. Då loggas alla personens enheter ut, och du får en ny länk att skicka.

Fler svar finns i [handboken](docs/handbok.md#vanliga-frågor).

---

<sub>Delarna, märkena, kunderna och priserna på bilderna är påhittade. Ska du bygga eller köra programmet själv? Läs <a href="docs/utveckling.md">För utvecklare</a>.</sub>
