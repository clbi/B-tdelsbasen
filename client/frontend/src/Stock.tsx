import { useEffect, useState } from 'react';
import { get, post, type ArticleWithStock, type Location, type Outcome } from './api';
import { formatPrice, priceToText, textToPrice, textToQuantity } from './format';
import { Help, TipButton } from './Tip';
import { ErrorText, Field, TextField, useAction } from './ui';

const actions = {
  in: { label: 'Lägg till', quantity: 'Antal', explanation: 'När det har kommit en leverans. Antalet läggs till det som redan finns på platsen.' },
  out: { label: 'Minska antal', quantity: 'Antal', explanation: 'När en del är såld eller slängd. Delar som du använder i ett jobb åt en kund räknas som sålda.' },
  move: { label: 'Flytta', quantity: 'Antal', explanation: 'När delar byter plats, till exempel från hyllan till bussen. Totalen ändras inte.' },
  count: { label: 'Räkna', quantity: 'Antal som finns på platsen', explanation: 'När du har räknat på hyllan. Det du skriver ersätter det gamla antalet på platsen.' },
};
type Action = keyof typeof actions;

const outcomes: Record<Outcome, string> = { sold: 'Såld', scrapped: 'Slängd' };

export function Stock({ article, onChanged }: { article: ArticleWithStock; onChanged: (article: ArticleWithStock) => void }) {
  const [action, setAction] = useState<Action>();
  const [done, setDone] = useState('');
  return (
    <section className="section" aria-label="Lagersaldo">
      <div className="with-help">
        <h3>I lager: {article.total_quantity}</h3>
        <Help about="I lager">Antalet på alla lagerplatser tillsammans. Listan visar hur många som ligger på varje plats.</Help>
      </div>
      {article.stock.length === 0 && <p>Inga i lager. Tryck på Lägg till när du lägger delar på en hylla. Ska ni inte ha delen mer kan du ta bort artikeln längre ner.</p>}
      {article.stock.length > 0 && (
        <ul className="stock">
          {article.stock.map((s) => (
            <li key={s.location_id}>
              <span>{s.location_code}{s.location_name && `, ${s.location_name}`}</span>
              <strong>{s.quantity}</strong>
            </li>
          ))}
        </ul>
      )}
      <div className="stock-actions">
        {(Object.keys(actions) as Action[]).map((key) => (
          <TipButton
            key={key}
            tip={actions[key].explanation}
            className="button quiet"
            aria-pressed={action === key}
            disabled={(key === 'out' || key === 'move') && article.stock.length === 0}
            onClick={() => {
              setDone('');
              setAction(action === key ? undefined : key);
            }}
          >
            {actions[key].label}
          </TipButton>
        ))}
      </div>
      {action && (
        <StockForm
          key={action}
          action={action}
          article={article}
          onDone={(next, message) => {
            onChanged(next);
            setDone(message);
            setAction(undefined);
          }}
        />
      )}
      <p role="status" className="done">{done}</p>
    </section>
  );
}

function StockForm({ action, article, onDone }: { action: Action; article: ArticleWithStock; onDone: (article: ArticleWithStock, message: string) => void }) {
  const [locations, setLocations] = useState<Location[]>();
  const [from, setFrom] = useState(String(article.stock[0]?.location_id ?? ''));
  const [to, setTo] = useState('');
  const [quantity, setQuantity] = useState('');
  const [outcome, setOutcome] = useState<Outcome>();
  const [price, setPrice] = useState(priceToText(article.price_ore));
  const [reason, setReason] = useState('');
  const { busy, error, setError, run, submit } = useAction();

  useEffect(() => {
    void run(async () => setLocations(await get<Location[]>('/api/locations')));
    // Once, when the form opens.
  }, []);

  const inStock = article.stock.map((s) => ({ id: s.location_id, code: `${s.location_code} (${s.quantity})`, name: '' }));

  async function save() {
    const n = textToQuantity(quantity);
    if (n === undefined || (n === 0 && action !== 'count')) {
      setError('Skriv antalet med siffror.');
      return;
    }
    const path = `/api/articles/${article.id}/stock`;
    const location_id = Number(from);
    const code = (id: string) => locations?.find((l) => String(l.id) === id)?.code;
    if (action === 'move') {
      onDone(await post(`${path}/move`, { from_location_id: location_id, to_location_id: Number(to), quantity: n, reason }), `Klart. ${n} flyttade från ${code(from)} till ${code(to)}.`);
    } else if (action === 'count') {
      onDone(await post(`${path}/count`, { location_id, quantity: n, reason }), `Klart. Antalet på ${code(from)} är nu ${n}.`);
    } else if (action === 'in') {
      onDone(await post(`${path}/adjust`, { location_id, delta: n, reason }), `Klart. ${n} tillagda på ${code(from)}.`);
    } else if (outcome === 'sold') {
      const price_ore = textToPrice(price);
      if (price_ore === undefined) {
        setError('Skriv priset i kronor, till exempel 349,50.');
        return;
      }
      onDone(
        await post(`${path}/remove`, { location_id, quantity: n, outcome, price_ore, reason }),
        `Klart. ${n} ${n === 1 ? 'såld' : 'sålda'} från ${code(from)}${price_ore === null ? '' : ` för ${formatPrice(n * price_ore)}`}.`,
      );
    } else {
      onDone(
        await post(`${path}/remove`, { location_id, quantity: n, outcome, reason }),
        `Klart. ${n} ${n === 1 ? 'slängd' : 'slängda'} från ${code(from)}.`,
      );
    }
  }

  if (!locations) return <ErrorText>{error}</ErrorText>;
  if (locations.length === 0) return <p>Lägg först upp en lagerplats under Lagerplatser.</p>;
  return (
    <form className="stock-form" onSubmit={submit(save)}>
      <p>{actions[action].explanation}</p>
      <div className="columns">
        <LocationSelect
          label={action === 'move' ? 'Från' : 'Lagerplats'}
          value={from}
          onChange={setFrom}
          locations={action === 'out' || action === 'move' ? inStock : locations}
        />
        {action === 'move' && (
          <LocationSelect label="Till" value={to} onChange={setTo} locations={locations.filter((l) => String(l.id) !== from)} />
        )}
        <TextField label={actions[action].quantity} value={quantity} onChange={setQuantity} inputMode="numeric" required />
      </div>
      {action === 'out' && (
        <fieldset className="choice">
          <legend>Vad hände?</legend>
          {(Object.keys(outcomes) as Outcome[]).map((key) => (
            <label key={key} className="check">
              <input type="radio" name="outcome" required checked={outcome === key} onChange={() => setOutcome(key)} />
              {outcomes[key]}
            </label>
          ))}
        </fieldset>
      )}
      {action === 'out' && outcome === 'sold' && (
        <TextField
          label="Pris per styck, kr"
          value={price}
          onChange={setPrice}
          help="Det kunden betalade för en del, med moms. Ändra om du gav rabatt. Artikelns eget pris påverkas inte."
          hint={article.price_ore === null ? 'Artikeln har inget pris. Lämnar du tomt räknas försäljningen inte med i summan under Statistik.' : undefined}
          required={article.price_ore !== null}
          inputMode="decimal"
        />
      )}
      <TextField label="Anledning" value={reason} onChange={setReason} hint="Frivilligt, till exempel Service. Syns i historiken." />
      <ErrorText>{error}</ErrorText>
      <button className="button" disabled={busy}>{actions[action].label}</button>
    </form>
  );
}

function LocationSelect(props: { label: string; value: string; onChange: (id: string) => void; locations: Location[] }) {
  // Something chosen earlier may no longer be among the choices.
  const value = props.locations.some((l) => String(l.id) === props.value) ? props.value : '';
  return (
    <Field label={props.label}>
      {(id) => (
        <select id={id} required value={value} onChange={(e) => props.onChange(e.target.value)}>
          <option value="" disabled>Välj plats</option>
          {props.locations.map((l) => (
            <option key={l.id} value={l.id}>{l.code}{l.name && `, ${l.name}`}</option>
          ))}
        </select>
      )}
    </Field>
  );
}
