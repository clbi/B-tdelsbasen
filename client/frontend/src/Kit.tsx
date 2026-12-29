import { useEffect, useState } from 'react';
import { get, post, put, type Article, type ArticleWithStock, type Part } from './api';
import { formatPrice, pickParts, priceToText, textToPrice, textToQuantity } from './format';
import { go } from './route';
import { Help, TipButton } from './Tip';
import { ErrorText, Field, TextField, useAction } from './ui';

type Props = { article: ArticleWithStock; onChanged: (article: ArticleWithStock) => void };

const explanation = 'En sats är en artikel som består av andra artiklar, till exempel en servicesats med filter och tändstift. Den har eget nummer och pris. Programmet räknar ut hur många satser delarna räcker till, och minskar antalet på delarna när du säljer en sats.';

/** What the article is made of. Not shown for servers older than kits. */
export function Contents({ article, onChanged }: Props) {
  const [editing, setEditing] = useState(false);
  const [done, setDone] = useState('');
  const { parts, part_of: partOf } = article;
  if (!parts || !partOf) return null;
  const isKit = parts.length > 0;
  const priced = parts.every((p) => p.price_ore !== null);
  const sum = parts.reduce((ore, p) => ore + (p.price_ore ?? 0) * p.quantity, 0);

  return (
    <section className="section" aria-label="Sats">
      <div className="with-help">
        <h3>{isKit ? 'Satsen består av' : 'Sats'}</h3>
        <Help about="Sats">{explanation}</Help>
      </div>
      {partOf.length > 0 && (
        <>
          <p>Artikeln ingår i:</p>
          <ul className="stock">
            {partOf.map((k) => (
              <li key={k.article_id}>
                <button type="button" className="link" onClick={() => go(`articles/${k.article_id}`)}>{k.article_number} {k.name}</button>
                {k.deleted_at && <span>Borttagen</span>}
              </li>
            ))}
          </ul>
        </>
      )}
      {!editing && isKit && (
        <>
          <ul className="stock">
            {parts.map((p) => (
              <li key={p.article_id}>
                <span>
                  <button type="button" className="link" onClick={() => go(`articles/${p.article_id}`)}>{p.article_number} {p.name}</button>
                  <span className="hint">{p.deleted_at ? 'Borttagen ur registret. Byt ut den eller lägg tillbaka den.' : `${inStock(p)} i lager`}</span>
                </span>
                <strong>{p.quantity} st</strong>
              </li>
            ))}
          </ul>
          <p>{priced ? `Delarna kostar ${formatPrice(sum)} var för sig.` : 'Någon av delarna saknar pris, så summan går inte att räkna ut.'}</p>
        </>
      )}
      {!editing && partOf.length === 0 && (
        article.stock.length > 0 ? (
          <p className="hint">Artikeln har ett eget antal i lager, så den kan inte bli en sats. Lägg upp en ny artikel för satsen.</p>
        ) : (
          <div className="actions">
            <TipButton
              tip={isKit ? 'Lägg till eller ta bort delar, eller ändra hur många som ingår.' : 'Välj vilka andra artiklar den här består av.'}
              className="button quiet"
              onClick={() => {
                setDone('');
                setEditing(true);
              }}
            >
              {isKit ? 'Ändra innehållet' : 'Gör till en sats'}
            </TipButton>
          </div>
        )
      )}
      {editing && (
        <ContentsForm
          article={article}
          parts={parts}
          onCancel={() => setEditing(false)}
          onSaved={(next) => {
            onChanged(next);
            setEditing(false);
            setDone(next.parts?.length ? 'Innehållet är sparat.' : 'Artikeln är inte en sats längre.');
          }}
        />
      )}
      <p role="status" className="done">{done}</p>
    </section>
  );
}

type Row = { id: number; label: string; quantity: string };

function ContentsForm({ article, parts, onCancel, onSaved }: { article: Article; parts: Part[]; onCancel: () => void; onSaved: (article: ArticleWithStock) => void }) {
  const [rows, setRows] = useState<Row[]>(parts.map((p) => ({ id: p.article_id, label: `${p.article_number} ${p.name}`, quantity: String(p.quantity) })));
  const { busy, error, setError, submit } = useAction();

  async function save() {
    const quantities = rows.map((r) => textToQuantity(r.quantity));
    if (quantities.some((n) => !n)) {
      setError('Skriv med siffror hur många av varje som ingår.');
      return;
    }
    onSaved(await put(`/api/articles/${article.id}/parts`, { parts: rows.map((r, i) => ({ article_id: r.id, quantity: quantities[i] })) }));
  }

  return (
    <form className="stock-form" onSubmit={submit(save)}>
      <p>{rows.length === 0 ? 'Sök upp delarna som ingår, en i taget.' : 'Skriv hur många av varje som ingår i en sats.'}</p>
      {rows.map((r) => (
        <div key={r.id} className="part">
          <Field label={r.label}>
            {(id) => (
              <input id={id} inputMode="numeric" autoComplete="off" required value={r.quantity}
                onChange={(e) => setRows(rows.map((other) => (other === r ? { ...r, quantity: e.target.value } : other)))} />
            )}
          </Field>
          <button type="button" className="button quiet" aria-label={`Ta bort ${r.label} ur satsen`} onClick={() => setRows(rows.filter((other) => other !== r))}>Ta bort</button>
        </div>
      ))}
      <FindPart
        exclude={[article.id, ...rows.map((r) => r.id)]}
        onFound={(a) => setRows([...rows, { id: a.id, label: `${a.article_number} ${a.name}`, quantity: '1' }])}
      />
      {rows.length === 0 && parts.length > 0 && <p>Sparar du utan delar blir artikeln en vanlig artikel igen.</p>}
      <ErrorText>{error}</ErrorText>
      <div className="actions">
        <button className="button" disabled={busy || (rows.length === 0 && parts.length === 0)}>Spara innehållet</button>
        <button type="button" className="button quiet" disabled={busy} onClick={onCancel}>Avbryt</button>
      </div>
    </form>
  );
}

const SHOWN = 6;

/** Searches the register for an article to put in the kit. */
function FindPart({ exclude, onFound }: { exclude: number[]; onFound: (article: Article) => void }) {
  const [query, setQuery] = useState('');
  const [found, setFound] = useState<Article[]>();
  const { error, run } = useAction();

  useEffect(() => {
    setFound(undefined);
    if (!query.trim()) return;
    const controller = new AbortController();
    const timer = setTimeout(() => void run(async () => {
      try {
        setFound(await get<Article[]>(`/api/articles?${new URLSearchParams({ q: query, limit: '50' })}`, controller.signal));
      } catch (err) {
        if (!controller.signal.aborted) throw err;
      }
    }), 200);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query]);

  // A kit can't be part of another.
  const choices = found?.filter((a) => !a.is_kit && !exclude.includes(a.id));
  return (
    <div>
      <Field label="Lägg till en del" hint={choices && choices.length > SHOWN ? 'Fler delar matchar. Skriv mer för att hitta rätt.' : undefined}>
        {(id) => (
          <input id={id} type="search" autoComplete="off" placeholder="Sök nummer, namn eller märke" value={query} onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && e.preventDefault() /* must not save the form */} />
        )}
      </Field>
      <ErrorText>{error}</ErrorText>
      {choices?.length === 0 && <p className="hint">Ingen annan del matchar. En sats kan inte ingå i en annan sats.</p>}
      {!!choices?.length && (
        <ul className="stock">
          {choices.slice(0, SHOWN).map((a) => (
            <li key={a.id}>
              <span>{a.article_number} {a.name}</span>
              <button type="button" className="link" aria-label={`Lägg till ${a.article_number} ${a.name}`}
                onClick={() => {
                  onFound(a);
                  setQuery('');
                }}
              >
                Lägg till
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const inStock = (p: Part) => p.stock.reduce((n, s) => n + s.quantity, 0);

/** Shown instead of the stock, which a kit has none of. */
export function KitStock({ article, parts, onChanged }: Props & { parts: Part[] }) {
  const [selling, setSelling] = useState(false);
  const [done, setDone] = useState('');
  const total = article.total_quantity;
  const short = parts.filter((p) => inStock(p) < p.quantity);

  return (
    <section className="section" aria-label="Lagersaldo">
      <div className="with-help">
        <h3>Räcker till: {total} {total === 1 ? 'sats' : 'satser'}</h3>
        <Help about="Räcker till">Så många satser går det att plocka ihop av delarna som finns i lager. Antalet ändras av sig självt när delarna gör det.</Help>
      </div>
      {short.length > 0 && <p>Det saknas {short.map((p) => p.name).join(', ')}.</p>}
      <div className="actions">
        <TipButton
          tip="När en kund köper satsen. Antalet minskar på alla delar som ingår."
          className="button quiet"
          aria-pressed={selling}
          disabled={total === 0}
          onClick={() => {
            setDone('');
            setSelling(!selling);
          }}
        >
          Sälj sats
        </TipButton>
      </div>
      {selling && total > 0 && (
        <SellForm
          article={article}
          parts={parts}
          onSold={(next, message) => {
            onChanged(next);
            setDone(message);
            setSelling(false);
          }}
        />
      )}
      <p role="status" className="done">{done}</p>
    </section>
  );
}

function SellForm({ article, parts, onSold }: { article: ArticleWithStock; parts: Part[]; onSold: (article: ArticleWithStock, message: string) => void }) {
  const [quantity, setQuantity] = useState('1');
  const [price, setPrice] = useState(priceToText(article.price_ore));
  const [reason, setReason] = useState('');
  /** What the user has typed instead of the suggestion, by part and location. */
  const [typed, setTyped] = useState<Record<string, string>>({});
  const { busy, error, setError, submit } = useAction();
  const n = textToQuantity(quantity) ?? 0;
  const enough = n <= article.total_quantity;
  const key = (p: Part, location: number) => `${p.article_id} ${location}`;
  const rows = n > 0 && enough ? parts.map((p) => {
    const picks = pickParts(p.stock, p.quantity * n);
    return { part: p, needed: p.quantity * n, places: p.stock.map((s, i) => ({ ...s, text: typed[key(p, s.location_id)] ?? String(picks[i]) })) };
  }) : [];

  async function save() {
    if (n === 0) {
      setError('Skriv antalet med siffror.');
      return;
    }
    if (!enough) {
      setError(`Delarna räcker bara till ${article.total_quantity}.`);
      return;
    }
    const price_ore = textToPrice(price);
    if (price_ore === undefined) {
      setError('Skriv priset i kronor, till exempel 349,50.');
      return;
    }
    const picks = [];
    for (const { part, needed, places } of rows) {
      let sum = 0;
      for (const place of places) {
        const taken = place.text.trim() === '' ? 0 : textToQuantity(place.text);
        if (taken === undefined) {
          setError('Skriv antalet med siffror.');
          return;
        }
        if (taken > place.quantity) {
          setError(`Det finns bara ${place.quantity} av ${part.name} på ${place.location_code}.`);
          return;
        }
        sum += taken;
        if (taken > 0) picks.push({ article_id: part.article_id, location_id: place.location_id, quantity: taken });
      }
      if (sum !== needed) {
        setError(`Det ska gå åt ${needed} av ${part.name}, men du har skrivit ${sum}.`);
        return;
      }
    }
    onSold(
      await post(`/api/articles/${article.id}/stock/sell-kit`, { quantity: n, price_ore, reason, picks }),
      `Klart. ${n} ${n === 1 ? 'såld' : 'sålda'}${price_ore === null ? '' : ` för ${formatPrice(n * price_ore)}`}. Antalet är minskat på delarna.`,
    );
  }

  return (
    <form className="stock-form" onSubmit={submit(save)}>
      <div className="columns">
        <TextField
          label="Antal satser"
          value={quantity}
          onChange={(next) => {
            setQuantity(next);
            setTyped({}); // suggested anew
          }}
          inputMode="numeric"
          required
        />
        <TextField
          label="Pris per sats, kr"
          value={price}
          onChange={setPrice}
          help="Det kunden betalade för en sats, med moms. Ändra om du gav rabatt. Artikelns eget pris påverkas inte."
          hint={article.price_ore === null ? 'Satsen har inget pris. Lämnar du tomt räknas försäljningen inte med i summan under Statistik.' : undefined}
          required={article.price_ore !== null}
          inputMode="decimal"
        />
      </div>
      {n > 0 && !enough && <p>Delarna räcker bara till {article.total_quantity}.</p>}
      {rows.length > 0 && <h4>Ta delarna här</h4>}
      {rows.map(({ part, needed, places }) => (
        <fieldset key={part.article_id} className="picks">
          <legend>{needed} st {part.name}</legend>
          {places.length === 1
            ? <p>{needed} från {place(places[0]!)}</p>
            : places.map((s) => (
              <label key={s.location_id}>
                <input inputMode="numeric" autoComplete="off" value={s.text} onChange={(e) => setTyped({ ...typed, [key(part, s.location_id)]: e.target.value })} />
                <span>från {place(s)} <span className="hint">{s.quantity} finns</span></span>
              </label>
            ))}
        </fieldset>
      ))}
      <TextField label="Anledning" value={reason} onChange={setReason} hint="Frivilligt, till exempel Service. Syns i historiken." />
      <ErrorText>{error}</ErrorText>
      <button className="button" disabled={busy}>Sälj</button>
    </form>
  );
}

const place = (s: { location_code: string; location_name: string }) => s.location_code + (s.location_name && `, ${s.location_name}`);
