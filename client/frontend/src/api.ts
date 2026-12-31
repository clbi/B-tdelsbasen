export type User = { id: number; username: string; name: string; passkeys: number };
export type Invited = { user: User; invite_url: string };
/** quantity is how many parts are there. Missing from servers that can't delete locations. */
export type Location = { id: number; code: string; name: string; quantity?: number };
export type StockLevel = { location_id: number; location_code: string; location_name: string; quantity: number };
export type Outcome = 'sold' | 'scrapped';
export type Movement = {
  id: number;
  kind: 'adjust' | 'count' | 'move';
  location_code: string;
  delta: number;
  quantity_after: number;
  /** What happened to parts that were taken out. Missing from servers older than sales. */
  outcome?: Outcome | null;
  /** What one part was sold for. */
  price_ore?: number | null;
  /** The kit that the parts were sold in. */
  kit_number?: string | null;
  reason: string;
  user_name: string;
  created_at: string;
};
export type ArticleInput = {
  article_number: string;
  name: string;
  description: string;
  brand: string;
  fits: string;
  price_ore: number | null;
  purchase_price_ore: number | null;
  visible_on_web: boolean;
};
/**
 * image_updated_at is missing without a picture, and from servers older than pictures.
 * is_kit is true if it is made of other articles. total_quantity is then how many the parts are enough for.
 * deleted_at is missing while the article is in use, and from servers that can't delete.
 */
export type Article = ArticleInput & { id: number; total_quantity: number; is_kit?: boolean; image_updated_at?: string | null; deleted_at?: string | null };
/** An article in a kit. quantity is how many there are in one kit. */
export type Part = {
  article_id: number;
  article_number: string;
  name: string;
  quantity: number;
  price_ore: number | null;
  deleted_at: string | null;
  stock: StockLevel[];
};
export type KitRef = { article_id: number; article_number: string; name: string; deleted_at: string | null };
/** parts and part_of are missing from servers older than kits. */
export type ArticleWithStock = Article & { stock: StockLevel[]; parts?: Part[]; part_of?: KitRef[] };
/** A customer's question from the web catalogue. article_id is null when the article number is gone. */
export type Inquiry = {
  id: number;
  name: string;
  contact: string;
  message: string;
  article_number: string;
  article_name: string;
  article_id: number | null;
  status: 'new' | 'answered' | 'closed';
  created_at: string;
  /** Suggested by an AI assistant. Missing from servers older than assistants. */
  reply_draft?: string;
};
/** An AI assistant that the user has let in. renewed_at is at most an hour before it was last used. */
export type AssistantConnection = { id: number; app: string; created_at: string; renewed_at: string };
/** address is what the user gives to the assistant. */
export type Assistants = { address: string; connections: AssistantConnection[] };
/** How mail about inquiries is set up. key_saved is about the register, not the server's own settings. */
export type MailStatus = { ready: boolean; key_saved: boolean; from: string; to: string };
/** Sums in öre. Articles in stock without a price are counted instead. */
export type StockValue = { quantity: number; price_ore: number; purchase_price_ore: number; without_price: number; without_purchase_price: number };
/** month is like 2026-12. The sums leave out parts without a price. scrapped_ore is what they were bought for. */
export type MonthlySales = {
  month: string;
  sold: number;
  sold_ore: number;
  sold_without_price: number;
  scrapped: number;
  scrapped_ore: number;
  scrapped_without_purchase_price: number;
};
export type Statistics = { stock: StockValue; months: MonthlySales[] };
/** One time that parts were sold or scrapped. The prices are for one part. */
export type Removal = {
  id: number;
  article_id: number;
  article_number: string;
  article_name: string;
  outcome: Outcome;
  quantity: number;
  price_ore: number | null;
  purchase_price_ore: number | null;
  user_name: string;
  created_at: string;
};
export type ImportChange = {
  field: 'name' | 'brand' | 'fits' | 'description' | 'price_ore' | 'purchase_price_ore' | 'quantity';
  /** Where, if it is the quantity. */
  location_code?: string;
  from: string | number | null;
  to: string | number;
};
/** Rows in an Excel file that need a look. */
export type ImportRemark = { code: string; rows: number[]; article_number: string; value: string };
/** What an import of an Excel file would do. Changes to articles in use are only made if asked for. */
export type ImportPlan = {
  new: { article_number: string; name: string; price_ore: number | null; stock: { location_code: string; quantity: number }[] }[];
  new_locations: string[];
  changed: { article_id: number; article_number: string; name: string; changes: ImportChange[] }[];
  unchanged: number;
  skipped: ImportRemark[];
  notes: ImportRemark[];
  fingerprint: string;
};
export type Imported = { created: number; changed: number };
/** A USB drive that is plugged in. */
export type Drive = { path: string; name: string; free: number; last_backup?: string };
export type SavedBackup = { file: string; saved_at: string };
/** The last backup this computer saved, and why the latest automatic one failed. */
export type BackupStatus = { last_backup?: string; failure?: string };
export type ClientState = { server: string; logged_in: boolean; version?: string };
/** The version that is downloaded and waits to be installed, if any, and what the program does about updates while it starts. */
export type UpdateStatus = { ready: string; starting: '' | 'checking' | 'downloading' };

export class ApiError extends Error {
  constructor(readonly code: string, message: string) {
    super(message);
  }
}

/** Dispatched on window when the server no longer accepts the session. */
export const LOGGED_OUT = 'logged-out';

/** True in the browser version, which the API serves. False in the Windows client. */
export const WEB = import.meta.env.MODE === 'web';

/** Where the browser version is, without the last slash. Empty in the Windows client. */
const base = import.meta.env.BASE_URL.slice(0, -1);

async function send(path: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(base + path, init);
  } catch (err) {
    if (init?.signal?.aborted) throw err;
    throw new ApiError('unreachable', String(err));
  }
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  return answer(await send(path, {
    method,
    signal,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  }));
}

async function answer<T>(res: Response): Promise<T> {
  if (!res.ok) throw await failure(res);
  return res.status === 204 ? (undefined as T) : res.json();
}

async function failure(res: Response): Promise<ApiError> {
  // A path that the server doesn't know gets no JSON. The Windows client can be updated before the server is.
  const unknown = res.status === 404 || res.status === 405 ? 'old_server' : 'internal';
  const { code, message } = await res.json().catch(() => ({ code: unknown, message: res.statusText }));
  if (code === 'not_logged_in') window.dispatchEvent(new Event(LOGGED_OUT));
  return new ApiError(code, message);
}

/** Fetches a file and lets the browser save it under the given name. */
export async function download(path: string, name: string): Promise<void> {
  const res = await send(path);
  if (!res.ok) throw await failure(res);
  const link = document.createElement('a');
  link.href = URL.createObjectURL(await res.blob());
  link.download = name;
  link.click();
  // Some browsers read the file only after the click has returned.
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}

export const get = <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal);
export const post = <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {});
export const put = <T>(path: string, body: unknown) => request<T>('PUT', path, body);

/** Sent as plain bytes. A Blob may not reach the Windows client, which answers its web view itself. */
export const setImage = async (articleID: number, jpeg: Blob) =>
  answer<ArticleWithStock>(await send(`/api/articles/${articleID}/image`, { method: 'PUT', headers: { 'Content-Type': 'image/jpeg' }, body: await jpeg.arrayBuffer() }));

const sendWorkbook = async <T>(path: string, body: ArrayBuffer) =>
  answer<T>(await send(path, { method: 'POST', headers: { 'Content-Type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }, body }));

export const previewImport = (workbook: ArrayBuffer) => sendWorkbook<ImportPlan>('/api/import/preview', workbook);
/** Takes the same workbook as the preview, and the preview's fingerprint. */
export const startImport = (workbook: ArrayBuffer, fingerprint: string, update: boolean) =>
  sendWorkbook<Imported>(`/api/import?${new URLSearchParams({ fingerprint, update: String(update) })}`, workbook);

/** Where the picture is, or undefined if there is none. The address changes with the picture. */
export const imageURL = (a: Article) => (a.image_updated_at ? `${base}/api/articles/${a.id}/image?v=${Date.parse(a.image_updated_at)}` : undefined);

const messages: Record<string, string> = {
  unreachable: 'Servern går inte att nå. Kontrollera internetanslutningen och försök igen.',
  old_server: 'Servern behöver uppdateras innan det här fungerar.',
  invalid_server: 'Adressen ska börja med https och bara innehålla ett servernamn.',
  wrong_server: 'Adressen svarar, men det är inte Båtdelsbasen.',
  login_failed: 'Inloggningen godkändes inte. Försök igen.',
  login_cancelled: 'Inloggningen avbröts eller tog för lång tid.',
  not_logged_in: 'Du har loggats ut. Logga in igen.',
  backup_failed: 'Servern kunde inte ta fram en hel kopia. Ingen backup är sparad. Försök igen.',
  bad_backup: 'Kopian är skadad eller inte från Båtdelsbasen. Registret är oförändrat. Välj en annan.',
  newer_backup: 'Kopian är gjord med en nyare version av registret. Servern behöver uppdateras först. Registret är oförändrat.',
  backup_unreadable: 'Kopian går inte att läsa från USB-minnet. Registret är oförändrat. Välj en annan.',
  restore_failed: 'Servern kunde inte läsa tillbaka kopian. Registret är oförändrat. Försök igen.',
  restore_unknown: 'Servern svarade inte, så det är osäkert om registret byttes ut. Titta under Artiklar innan du försöker igen.',
  drive_missing: 'USB-minnet sitter inte i längre. Sätt i det och försök igen.',
  drive_full: 'USB-minnet är fullt. Ta bort något från det eller använd ett annat.',
  drive_failed: 'Det gick inte att spara på USB-minnet. Se till att det sitter i ordentligt och inte är skrivskyddat, eller prova ett annat.',
  no_update: 'Det finns ingen ny version att installera.',
  update_failed: 'Den nya versionen gick inte att starta. Stäng programmet och öppna det igen.',
  bad_picture: 'Bilden går inte att läsa. Prova en annan, helst i formatet JPG eller PNG.',
  file_unreadable: 'Filen går inte att läsa. Stäng den i Excel och försök igen.',
  bad_workbook: 'Filen går inte att läsa. Öppna den i Excel, välj Spara som och formatet Excel-arbetsbok (.xlsx), och prova igen.',
  no_number_column: 'Filen har ingen kolumn med rubriken Artikelnummer. Skriv rubriken överst och prova igen.',
  workbook_too_big: 'Filen är för stor. Dela upp den i flera med högst 10 000 rader i varje.',
  register_changed: 'Registret har ändrats sedan filen lästes, så inget är sparat. Välj filen igen.',
  price_required: 'Artikeln behöver ett pris för att synas på webben.',
  mail_not_set_up: 'Lägg in nyckeln och adresserna först.',
  mail_address: 'En av mejladresserna ser inte rätt ut. Inget är sparat.',
  mail_key_refused: 'Resend godtar inte nyckeln, så inget är sparat. Kontrollera att du fick med hela.',
  mail_refused: 'Resend tog inte emot mejlet. Kontrollera att nyckeln gäller och att avsändarens domän är verifierad hos Resend.',
  mail_unreachable: 'Servern får inte kontakt med Resend just nu. Försök igen om en stund.',
  insufficient_stock: 'Det finns inte så många på platsen.',
  is_kit: 'Artikeln är en sats. Ändra antalet på delarna i stället.',
  has_stock: 'Artikeln har ett eget antal i lager, så den kan inte bli en sats.',
  nested_kit: 'En sats kan inte ingå i en annan sats.',
  in_kit: 'Artikeln ingår i en sats. Ta bort den ur satsen först.',
  location_not_empty: 'Det ligger delar på platsen nu, så den är kvar. Flytta dem först.',
  location_taken: 'Artikeln låg på en lagerplats som är borttagen, och en annan plats har fått samma kod. Byt kod på den platsen först.',
  wrong_picks: 'Satsens innehåll har ändrats. Stäng artikeln, öppna den igen och försök på nytt.',
  duplicate: 'Det finns redan en med samma nummer eller namn.',
  not_found: 'Den finns inte längre.',
  invalid: 'Något av värdena går inte att använda.',
};

export function explain(err: unknown): string {
  const code = err instanceof DOMException && err.name === 'NotAllowedError' ? 'login_cancelled' : err instanceof ApiError && err.code;
  return (code && messages[code]) || 'Något gick fel. Försök igen.';
}
