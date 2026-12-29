import { useEffect, useState } from 'react';
import { explain, get, type ArticleWithStock, type Movement } from './api';
import { formatPrice, formatTime } from './format';
import { Help } from './Tip';
import { ErrorText } from './ui';

const LIMIT = 50;
const kinds = { adjust: '', count: 'Räknat', move: 'Flytt' };

function describe(m: Movement): string {
  if (m.kit_number) return `Sålt i satsen ${m.kit_number}`;
  if (m.outcome === 'sold') return m.price_ore == null ? 'Sålt utan pris' : `Sålt för ${formatPrice(m.price_ore)} styck`;
  if (m.outcome === 'scrapped') return 'Slängt';
  return kinds[m.kind] || (m.delta > 0 ? 'Tillagt' : 'Minskat');
}

/** Shows the latest changes, and loads them again whenever the article changes. */
export function History({ article }: { article: ArticleWithStock }) {
  const [movements, setMovements] = useState<Movement[]>([]);
  const [error, setError] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    get<Movement[]>(`/api/articles/${article.id}/movements?limit=${LIMIT}`, controller.signal).then(
      (next) => {
        setMovements(next);
        setError('');
      },
      (err) => {
        if (!controller.signal.aborted) setError(explain(err));
      },
    );
    return () => controller.abort();
  }, [article]);

  return (
    <section className="section" aria-label="Historik">
      <div className="with-help">
        <h3>Historik</h3>
        <Help about="Historik">Alla antal som har lagts till, minskats, flyttats eller räknats, med det senaste först. +5 betyder att fem kom till, -2 att två försvann. Efter ”nu” står hur många som blev kvar på platsen.</Help>
      </div>
      <ErrorText>{error}</ErrorText>
      {movements.length === 0 && !error && <p className="hint">Saldot har inte ändrats än.</p>}
      <ol className="history">
        {movements.map((m) => (
          <li key={m.id}>
            <strong>{m.delta > 0 ? `+${m.delta}` : m.delta}</strong>
            <span>
              {m.location_code ? `${m.location_code}, nu ${m.quantity_after}` : `Sats, räckte sedan till ${m.quantity_after}`}
              <span className="hint">
                {[describe(m), m.reason, m.user_name, formatTime(m.created_at)].filter(Boolean).join(' · ')}
              </span>
            </span>
          </li>
        ))}
      </ol>
      {movements.length === LIMIT && <p className="hint">De {LIMIT} senaste ändringarna visas.</p>}
    </section>
  );
}
