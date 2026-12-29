import { useEffect, useState } from 'react';
import { get, type MonthlySales, type Removal, type Statistics as Numbers } from './api';
import { formatDay, formatMonth, formatPrice, formatTime } from './format';
import { go } from './route';
import { Help } from './Tip';
import { ErrorText, useAction } from './ui';

const PAGE_SIZE = 50;

export function Statistics() {
  const [numbers, setNumbers] = useState<Numbers>();
  const [removals, setRemovals] = useState<Removal[]>([]);
  const [more, setMore] = useState(false);
  const { busy, error, run } = useAction();

  async function loadRemovals(offset: number) {
    const page = await get<Removal[]>(`/api/removals?limit=${PAGE_SIZE}&offset=${offset}`);
    setRemovals((shown) => [...shown.slice(0, offset), ...page]);
    setMore(page.length === PAGE_SIZE);
  }
  useEffect(() => {
    void run(async () => {
      setNumbers(await get<Numbers>('/api/statistics'));
      await loadRemovals(0);
    });
  }, []);

  return (
    <main className="page">
      <h1>Statistik</h1>
      <ErrorText>{error}</ErrorText>
      {numbers && <StockValue stock={numbers.stock} />}
      {numbers && <Sales months={numbers.months} />}
      {removals.length > 0 && (
        <section className="section statistics" aria-label="Sålt och slängt">
          <h2>Sålt och slängt</h2>
          <table className="cards">
            <thead>
              <tr>
                <th>Artikel</th>
                <th>Vad</th>
                <th className="number">Antal</th>
                <th className="number">Summa <Help about="Summa">Det kunden betalade, med moms. För slängda delar är det inköpspriset. Tomt betyder att priset saknades.</Help></th>
                <th>Vem och när</th>
              </tr>
            </thead>
            <tbody>
              {removals.map((r) => (
                <tr key={r.id}>
                  <td><button type="button" className="link" onClick={() => go(`articles/${r.article_id}`)}>{r.article_name}</button> {r.article_number}</td>
                  <td>{r.outcome === 'sold' ? 'Såld' : 'Slängd'}</td>
                  <td className="number" data-label="Antal">{r.quantity}</td>
                  <td className="number" data-label="Summa">{total(r)}</td>
                  <td>{r.user_name}, {formatTime(r.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {more && <div className="actions"><button type="button" className="button quiet" disabled={busy} onClick={() => run(() => loadRemovals(removals.length))}>Visa fler</button></div>}
        </section>
      )}
    </main>
  );
}

function total(r: Removal): string {
  const price = r.outcome === 'sold' ? r.price_ore : r.purchase_price_ore;
  return formatPrice(price === null ? null : price * r.quantity);
}

function StockValue({ stock }: { stock: Numbers['stock'] }) {
  const missing = (count: number, what: string) =>
    count > 0 ? `${count} ${count === 1 ? 'artikel' : 'artiklar'} i lager saknar ${what} och är inte med i summan.` : '';
  return (
    <section className="section statistics" aria-label="Lagervärde">
      <div className="with-help">
        <h2>Lagervärde</h2>
        <Help about="Lagervärde">Antalet på alla lagerplatser gånger artikelns pris i dag. Ändrar du ett pris ändras lagervärdet.</Help>
      </div>
      <dl className="tiles">
        <Tile label="I inköpspris" figure={formatPrice(stock.purchase_price_ore)} detail={missing(stock.without_purchase_price, 'inköpspris')} />
        <Tile label="I försäljningspris, med moms" figure={formatPrice(stock.price_ore)} detail={missing(stock.without_price, 'pris')} />
        <Tile label="Delar i lager" figure={stock.quantity.toLocaleString('sv-SE')} />
      </dl>
    </section>
  );
}

function Sales({ months }: { months: MonthlySales[] }) {
  const thisMonth = formatDay(new Date()).slice(0, 7);
  const period = (label: string, start: string) => {
    const chosen = months.filter((m) => m.month.startsWith(start));
    const sum = (key: 'sold' | 'sold_ore' | 'sold_without_price') => chosen.reduce((n, m) => n + m[key], 0);
    const without = sum('sold_without_price');
    return (
      <Tile
        label={label}
        figure={formatPrice(sum('sold_ore'))}
        detail={`${sum('sold')} ${sum('sold') === 1 ? 'del' : 'delar'}${without > 0 ? `, varav ${without} utan pris` : ''}`}
      />
    );
  };
  return (
    <section className="section statistics" aria-label="Försäljning">
      <div className="with-help">
        <h2>Sålt för</h2>
        <Help about="Sålt för">Det kunderna har betalat, med moms. Här räknas bara det som markerats som sålt under Minska antal eller Sälj sats. En såld sats räknas som en del. Flyttar och räkning är inte med.</Help>
      </div>
      <dl className="tiles">
        {period('Den här månaden', thisMonth)}
        {period('I år', thisMonth.slice(0, 4))}
        {period('Totalt', '')}
      </dl>
      {months.length === 0 && <p>Inget är sålt eller slängt än. Välj en artikel, tryck på Minska antal och sedan Såld eller Slängd.</p>}
      {months.length > 0 && (
        <table className="cards">
          <thead>
            <tr>
              <th>Månad</th>
              <th className="number">Sålda</th>
              <th className="number">Sålt för</th>
              <th className="number">Slängda</th>
              <th className="number">Slängt för <Help about="Slängt för">Vad de slängda delarna kostade i inköp. Delar utan inköpspris är inte med i summan.</Help></th>
            </tr>
          </thead>
          <tbody>
            {months.map((m) => (
              <tr key={m.month}>
                <td>{formatMonth(m.month)}</td>
                <td className="number" data-label="Sålda">{m.sold}</td>
                <td className="number" data-label="Sålt för">{formatPrice(m.sold_ore)}</td>
                <td className="number" data-label="Slängda">{m.scrapped}</td>
                <td className="number" data-label="Slängt för">{formatPrice(m.scrapped_ore)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function Tile({ label, figure, detail }: { label: string; figure: string; detail?: string }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd className="figure">{figure}</dd>
      {detail && <dd className="hint">{detail}</dd>}
    </div>
  );
}
