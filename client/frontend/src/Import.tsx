import { useRef, useState } from 'react';
import { ApiError, previewImport, startImport, WEB, type Imported, type ImportChange, type ImportPlan, type ImportRemark } from './api';
import { formatPrice } from './format';
import { go } from './route';
import { TipButton } from './Tip';
import { ErrorText, useAction } from './ui';

const fields: Record<ImportChange['field'], string> = {
  name: 'Benämning',
  brand: 'Märke',
  fits: 'Passar till',
  description: 'Beskrivning',
  price_ore: 'Pris',
  purchase_price_ore: 'Inköpspris',
  quantity: 'Antal',
};

const articles = (n: number) => (n === 1 ? '1 artikel' : `${n} artiklar`);
const list = new Intl.ListFormat('sv-SE');

function where({ rows, article_number }: ImportRemark) {
  return `${rows.length === 1 ? 'Rad' : 'Raderna'} ${list.format(rows.map(String))}${article_number && `, ${article_number}`}`;
}

function why({ code, value }: ImportRemark): string {
  switch (code) {
    case 'no_number': return `Artikelnummer saknas${value && ` för ${value}`}.`;
    case 'bad_price': return `Priset "${value}" går inte att läsa.`;
    case 'bad_quantity': return `Antalet "${value}" är inte ett helt antal.`;
    case 'different_names': return 'Samma nummer men olika benämningar. Rätta numret på den som är fel.';
    case 'added_up': return 'Samma nummer och låda på flera rader. Antalen läggs ihop.';
    case 'different_prices': return 'Olika priser. Det på den sista raden används.';
    default: return 'Raden behöver kontrolleras.';
  }
}

const shown = (field: ImportChange['field'], value: string | number | null) =>
  value === null || value === '' ? 'tomt' : field.endsWith('price_ore') ? formatPrice(Number(value)) : String(value);

function Remarks({ remarks }: { remarks: ImportRemark[] }) {
  return (
    <ul className="remarks">
      {remarks.map((r) => <li key={r.code + r.rows.join()}><strong>{where(r)}.</strong> {why(r)}</li>)}
    </ul>
  );
}

/** Reads articles from an Excel file, and shows what will happen before anything does. */
export function Import() {
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<{ name: string; bytes: ArrayBuffer }>();
  const [plan, setPlan] = useState<ImportPlan>();
  const [update, setUpdate] = useState(false);
  const [done, setDone] = useState<Imported>();
  const { busy, error, run } = useAction();

  const choose = (chosen: File) => run(async () => {
    setPlan(undefined);
    setDone(undefined);
    setUpdate(false);
    const bytes = await chosen.arrayBuffer().catch(() => {
      throw new ApiError('file_unreadable', 'the browser cannot read the file');
    });
    setFile({ name: chosen.name, bytes });
    setPlan(await previewImport(bytes));
  });

  const start = (bytes: ArrayBuffer, { fingerprint }: ImportPlan) => run(async () => {
    try {
      setDone(await startImport(bytes, fingerprint, update));
      setPlan(undefined);
    } catch (err) {
      // What is shown is no longer what would happen.
      if (err instanceof ApiError && err.code === 'register_changed') setPlan(undefined);
      throw err;
    }
  });

  const count = plan ? plan.new.length + (update ? plan.changed.length : 0) : 0;
  const unnamed = plan?.new.filter((a) => a.name === a.article_number).length ?? 0;
  return (
    <main className="page">
      <h1>Importera från Excel</h1>
      <p className="lead">
        Läs in artiklar från en Excelfil. Du får se vad som händer innan något sparas.
      </p>
      <section className="section">
        {!plan && (
          <>
            <h2>Så ska filen se ut</h2>
            <p>
              En rad per artikel, med rubrikerna <strong>Artikelnummer</strong>, <strong>Benämning</strong>, <strong>Pris</strong>, <strong>Låda</strong> och <strong>Antal</strong> överst.
              Bara numret måste vara ifyllt. Priset är det kunden betalar, inklusive moms.
            </p>
            <p className="hint">
              En fil från Exportera till Excel går också bra. Då läses även märke, passar till, beskrivning och inköpspris. Det som är tomt i filen ändrar inget i registret.
            </p>
          </>
        )}
        <div className="actions">
          <input
            ref={input}
            type="file"
            aria-label="Välj Excelfil"
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            hidden // the button opens it
            onChange={(e) => {
              const chosen = e.target.files?.[0];
              e.target.value = ''; // so that the same file can be chosen again
              if (chosen) void choose(chosen);
            }}
          />
          <TipButton tip="Läser filen och visar vad som skulle hända. Inget sparas än." className={plan ? 'button quiet' : 'button'} disabled={busy} onClick={() => input.current?.click()}>
            {busy && !plan ? 'Läser filen' : plan || done ? 'Välj en annan fil' : 'Välj fil'}
          </TipButton>
        </div>
        {!plan && <ErrorText>{error}</ErrorText>}
        {done && (
          <div className="notice" role="status">
            <p>
              <strong>Importen är klar.</strong> {articles(done.created)} har lagts upp{done.changed > 0 && ` och ${articles(done.changed)} har ändrats`}.
            </p>
            <div className="actions"><button type="button" className="button quiet" onClick={() => go('articles')}>Visa artiklarna</button></div>
          </div>
        )}
      </section>

      {plan && file && (
        <>
          <section className="section import-part" aria-label="Kontrollera">
            <h2>Kontrollera {file.name}</h2>
            <dl className="tiles">
              <div><dt>Nya</dt><dd className="figure">{plan.new.length}</dd></div>
              <div><dt>Finns redan, skiljer sig</dt><dd className="figure">{plan.changed.length}</dd></div>
              <div><dt>Finns redan, likadana</dt><dd className="figure">{plan.unchanged}</dd></div>
              <div><dt>Kan inte läsas in</dt><dd className="figure">{plan.skipped.length}</dd></div>
            </dl>
          </section>

          {plan.skipped.length > 0 && (
            <section className="section import-part" aria-label="Kan inte läsas in">
              <h2>Kan inte läsas in</h2>
              <p>De här raderna hoppas över. Rätta dem i Excel och läs in filen igen när du vill. Det som redan är inläst läggs inte upp två gånger.</p>
              <Remarks remarks={plan.skipped} />
            </section>
          )}

          {plan.changed.length > 0 && (
            <section className="section import-part" aria-label="Finns redan">
              <h2>Finns redan</h2>
              <label className="check">
                <input type="checkbox" checked={update} disabled={busy} onChange={(e) => setUpdate(e.target.checked)} />
                <span>Ändra {plan.changed.length === 1 ? 'artikeln' : `de ${plan.changed.length} artiklarna`} här under till det som står i filen</span>
              </label>
              <p className="hint">
                Utan krysset lämnas de som de är. Är filen gammal kan antalen vara fel, till exempel om något har sålts sedan dess.
                {WEB ? ' Hämta gärna en backup först.' : ' Spara gärna en backup först.'}
              </p>
              <div className="scroll">
                <table className="cards">
                  <thead><tr><th>Artikelnr</th><th>Benämning</th><th>Ändras</th></tr></thead>
                  <tbody>
                    {plan.changed.map((a) => (
                      <tr key={a.article_id}>
                        <td>{a.article_number}</td>
                        <td>{a.name}</td>
                        <td>
                          {a.changes.map((c) => (
                            <div key={c.field + (c.location_code ?? '')}>
                              {fields[c.field]}{c.location_code && ` i ${c.location_code}`}: {shown(c.field, c.from)} → {shown(c.field, c.to)}
                            </div>
                          ))}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}

          {plan.new.length > 0 && (
            <section className="section import-part" aria-label="Nya artiklar">
              <h2>Nya artiklar</h2>
              {plan.new_locations.length > 0 && <p>Lagerplatser som läggs upp: {list.format(plan.new_locations)}.</p>}
              {unnamed > 0 && <p>{articles(unnamed)} saknar benämning och får sitt nummer som benämning.</p>}
              {plan.notes.length > 0 && <Remarks remarks={plan.notes} />}
              <p className="hint">De visas inte för kunderna förrän du kryssar i Syns på webben på artikeln.</p>
              <div className="scroll">
                <table className="cards">
                  <thead><tr><th>Artikelnr</th><th>Benämning</th><th className="number">Pris</th><th>Låda och antal</th></tr></thead>
                  <tbody>
                    {plan.new.map((a) => (
                      <tr key={a.article_number}>
                        <td>{a.article_number}</td>
                        <td>{a.name}</td>
                        <td className="number">{formatPrice(a.price_ore)}</td>
                        <td data-label={a.stock.length > 0 ? 'Låda' : undefined}>{a.stock.map((s) => `${s.location_code}: ${s.quantity} st`).join(', ')}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}

          <section className="section import-part" aria-label="Spara">
            <div className="actions">
              <button type="button" className="button" disabled={busy || count === 0} onClick={() => start(file.bytes, plan)}>
                {busy ? 'Sparar' : count === 0 ? 'Inget att importera' : `Importera ${articles(count)}`}
              </button>
              <button type="button" className="button quiet" disabled={busy} onClick={() => setPlan(undefined)}>Avbryt</button>
            </div>
            <ErrorText>{error}</ErrorText>
          </section>
        </>
      )}
    </main>
  );
}
