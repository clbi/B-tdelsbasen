/** What the API tells customers. It never sends the purchase price, the shelf or the quantity. */
export type Article = {
  id: number;
  article_number: string;
  name: string;
  description: string;
  brand: string;
  fits: string;
  price_ore: number;
  in_stock: boolean;
  image_updated_at: string | null;
};

/** Also in internal/httpapi/catalogue.go. */
const base = '/delar/api';

export class ApiError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

async function send(path: string, init: RequestInit): Promise<Response> {
  const res = await fetch(base + path, init);
  if (!res.ok) throw new ApiError((await res.json().catch(() => ({}))).code ?? 'internal');
  return res;
}

const get = async <T,>(path: string, signal: AbortSignal): Promise<T> => (await send(path, { signal })).json();

export const sendInquiry = (articleID: number, fields: Record<string, string>) =>
  send(`/articles/${articleID}/inquiries`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(fields) });

export const PAGE_SIZE = 48;

export const searchArticles = (query: string, offset: number, signal: AbortSignal) =>
  get<Article[]>(`/articles?${new URLSearchParams({ q: query, limit: String(PAGE_SIZE), offset: String(offset) })}`, signal);

export const getArticle = (id: number, signal: AbortSignal) => get<Article>(`/articles/${id}`, signal);

export const imageURL = (a: Article) => a.image_updated_at && `${base}/articles/${a.id}/image?v=${Date.parse(a.image_updated_at)}`;

const kronor = new Intl.NumberFormat('sv-SE', { style: 'currency', currency: 'SEK', trailingZeroDisplay: 'stripIfInteger' });
export const formatPrice = (ore: number) => kronor.format(ore / 100);
