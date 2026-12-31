# Båtdelsbasen

A spare parts register for a boat firm. Staff use a Windows client, or the same app in a browser; customers see a web catalogue. Both go through one Go API backed by Postgres.

## Language

**Article** (artikel): a kind of spare part, identified by its article number. Not a single physical item.
**Deleted article** (borttagen artikel): one that staff took out of the register. Kept with its stock and history, since the statistics need them, and can be put back. Not in the list, the catalogue, the export or the stock value. Its number can be used by a new article. Can't be changed until it is put back.
**Kit** (sats): an article made of other articles, its parts, with a number of each. Has a price of its own but no stock: how many there are is how many the parts in stock are enough for, and its purchase price is the sum of theirs. Can't be part of another kit. An article with stock can't be made a kit, and a part can't be deleted while a kit in use needs it.
**Location** (lagerplats): a place where parts are kept, identified by a code. An article can be kept at several.
**Deleted location** (borttagen lagerplats): one that staff took away when it was empty. Kept, since the stock history refers to it, but nothing can be put there. Adding the same code brings it back, and so does putting back a deleted article that was left there.
**Stock** (saldo): the quantity of one article at one location. Never negative.
**Stock movement** (lagerhändelse): a record of one change to stock: who, when, how much and why.
**Adjust** (lägg till / minska antal): change stock by a difference.
**Removal** (såld / slängd): an adjustment that takes out parts, marked as sold or scrapped. Parts used in a job for a customer are sold. Keeps the price of that moment. Adjustments from older clients have no mark and are not in the statistics.
**Kit sale** (sälj sats): takes the parts out from the locations that staff choose. Counts in the statistics as one sold part, at the price of the kit. The parts' own movements say which kit they were sold in and are not counted again.
**Stock value** (lagervärde): quantity times the article's price today, once at purchase price and once at price. Leaves out articles without one.
**Count** (räkna / inventera): set stock to the quantity actually found.
**Move** (flytta): take from one location and put at another, as one event.
**Visible on web** (syns på webben): staff's mark that customers may see the article. Requires a price.
**Web catalogue** (webbkatalogen): what customers see, at the root of the address: the articles that are visible on the web, with picture and price, and whether they are in stock. Never the purchase price, location or quantity.
**Picture** (bild): one photo per article, made small before it is sent. Part of the backup.
**Price** (pris): selling price in öre, including VAT.
**Purchase price** (inköpspris): what the firm paid, in öre. For staff only.
**Inquiry** (förfrågan): a customer's question about an article. It does not reserve stock, and nothing is paid online. Is new, answered or closed. Deleted 90 days after it is closed, but stays in the backups that were made before.
**Assistant** (AI-assistent): Claude or ChatGPT, let into the register by a member of staff with a passkey. Can search articles, read new inquiries and save suggested answers, and nothing else. Never told purchase prices, or customers' names and contact details other than what they write in the question.
**Suggested answer** (förslag på svar): what an assistant proposes to answer to a new inquiry. Staff read it, change it and send it themselves.
**Browser version** (webbversionen): the staff's app in a browser, under `/stmarin`. Not the web catalogue, which is for customers.
**Backup**: a copy of the register on a USB drive, made by the Windows client, by hand or daily by itself. The browser version can download the same file. The only copy there is. Holds no passkeys, sessions, links or connections to assistants.
**Restore** (läsa tillbaka): replace the whole register with a backup, from the client. Accounts and passkeys stay as they are.
**Export** (exportera): the whole register as an Excel workbook, with one row for each location that an article is at. The first columns are those of the firm's own list. It can be imported, but lacks pictures, history and what kits are made of, so it is not a backup.
**Import** (importera): add articles from an Excel workbook, after a preview. Changes articles in use only if staff ask for it. What the file leaves empty is left alone, and nothing is ever deleted. Quantities are recorded as counts. Rows with the same number are one article, unless their names differ: then they are skipped. Parts without a box end up at the location "Utan låda".
**Invite** (engångslänk): a link that lets a member of staff add one passkey to their account. Works once.
**Reset** (återställning): shuts out all of a person's passkeys, sessions, assistants and unused links, for example after a lost device.
