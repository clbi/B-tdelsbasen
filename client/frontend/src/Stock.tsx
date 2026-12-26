import { useEffect, useState } from 'react';
import { get, post, type ArticleWithStock, type Location } from './api';
import { textToQuantity } from './format';
import { ErrorText, Field, TextField, useAction } from './ui';

const actions = {
  in: { label: 'Ta in', quantity: 'Antal' },
  out: { label: 'Ta ut', quantity: 'Antal' },
  move: { label: 'Flytta', quantity: 'Antal' },
  count: { label: 'Räkna', quantity: 'Antal som finns på platsen' },
};
type Action = keyof typeof actions;

export function Stock({ article, onChanged }: { article: ArticleWithStock; onChanged: (article: ArticleWithStock) => void }) {
  const [action, setAction] = useState<Action>();
  return (
    <section className="section" aria-label="Lagersaldo">
      <h3>I lager: {article.total_quantity}</h3>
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
      <div className="actions">
        {(Object.keys(actions) as Action[]).map((key) => (
          <button
            key={key}
            type="button"
            className="button quiet"
            aria-pressed={action === key}
            disabled={(key === 'out' || key === 'move') && article.stock.length === 0}
            onClick={() => setAction(action === key ? undefined : key)}
          >
            {actions[key].label}
          </button>
        ))}
      </div>
      {action && (
        <StockForm
          key={action}
          action={action}
          article={article}
          onDone={(next) => {
            onChanged(next);
            setAction(undefined);
          }}
        />
      )}
    </section>
  );
}

function StockForm({ action, article, onDone }: { action: Action; article: ArticleWithStock; onDone: (article: ArticleWithStock) => void }) {
  const [locations, setLocations] = useState<Location[]>();
  const [from, setFrom] = useState(String(article.stock[0]?.location_id ?? ''));
  const [to, setTo] = useState('');
  const [quantity, setQuantity] = useState('');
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
    if (action === 'move') {
      onDone(await post(`${path}/move`, { from_location_id: location_id, to_location_id: Number(to), quantity: n, reason }));
    } else if (action === 'count') {
      onDone(await post(`${path}/count`, { location_id, quantity: n, reason }));
    } else {
      onDone(await post(`${path}/adjust`, { location_id, delta: action === 'in' ? n : -n, reason }));
    }
  }

  if (!locations) return <ErrorText>{error}</ErrorText>;
  if (locations.length === 0) return <p>Lägg först upp en lagerplats under Lagerplatser.</p>;
  return (
    <form className="stock-form" onSubmit={submit(save)}>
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
      <TextField label="Anledning" value={reason} onChange={setReason} hint="Frivilligt. Syns i historiken." />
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
