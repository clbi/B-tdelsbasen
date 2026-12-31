import { useCallback, useEffect, useId, useState } from 'react';
import { get, post, put, type Inquiry } from './api';
import { formatTime } from './format';
import { go } from './route';
import { Help } from './Tip';
import { ErrorText, useAction } from './ui';

const PAGE_SIZE = 50;
const statuses = { new: 'Ny', answered: 'Besvarad', closed: 'Avslutad' };

/** Customers' questions from the web catalogue. */
export function Inquiries({ onChanged }: { onChanged: () => void }) {
  const [inquiries, setInquiries] = useState<Inquiry[]>();
  const [shown, setShown] = useState(PAGE_SIZE);
  const [deleting, setDeleting] = useState<number>();
  const { busy, error, run } = useAction();

  const load = useCallback(async (count: number) => {
    const found: Inquiry[] = [];
    while (found.length < count) {
      const page = await get<Inquiry[]>(`/api/inquiries?limit=${PAGE_SIZE}&offset=${found.length}`);
      found.push(...page);
      if (page.length < PAGE_SIZE) break;
    }
    setInquiries(found);
    setShown(count);
  }, []);
  useEffect(() => {
    void run(() => load(PAGE_SIZE));
    // Once, when the page opens.
  }, []);

  const change = (action: () => Promise<unknown>) => run(async () => {
    await action();
    setDeleting(undefined);
    await load(shown);
    onChanged();
  });
  const setStatus = (i: Inquiry, status: Inquiry['status']) => change(() => put(`/api/inquiries/${i.id}`, { status }));

  return (
    <main className="page">
      <h1>Förfrågningar</h1>
      <p className="lead">
        Frågor från kunder på webben. Svara kunden på telefon eller mejl, och markera sedan förfrågan som besvarad så att kollegorna ser det.{' '}
        <Help about="Förfrågningar">
          En förfrågan reserverar inget i lagret. När affären är klar väljer du Avsluta. Avslutade förfrågningar tas bort av sig själva efter 90 dagar.
          De finns kvar i de backuper som redan är sparade.
        </Help>
      </p>
      <ErrorText>{error}</ErrorText>
      {inquiries?.length === 0 && <p className="empty">Inga förfrågningar än. De dyker upp här när en kund skickar en från webben.</p>}
      <ul className="inquiries">
        {inquiries?.map((i) => (
          <li key={i.id} className={i.status}>
            <div className="inquiry-head">
              <strong>
                {i.article_id === null
                  ? i.article_name
                  : <button type="button" className="link" onClick={() => go(`articles/${i.article_id}`)}>{i.article_name}</button>}
              </strong>
              <span className="status">{statuses[i.status]}</span>
            </div>
            <span className="hint">{i.article_number} · {formatTime(i.created_at)}</span>
            {i.message && <p className="message">{i.message}</p>}
            <p>{i.name}, <Contact value={i.contact} /></p>
            {i.status === 'new' && i.reply_draft && <Draft key={i.reply_draft} inquiry={i} draft={i.reply_draft} />}
            <div className="actions">
              {i.status === 'new' && <button type="button" className="button" disabled={busy} onClick={() => setStatus(i, 'answered')}>Markera besvarad</button>}
              {i.status !== 'closed' && <button type="button" className="button quiet" disabled={busy} onClick={() => setStatus(i, 'closed')}>Avsluta</button>}
              {i.status !== 'new' && <button type="button" className="button quiet" disabled={busy} onClick={() => setStatus(i, 'new')}>Öppna igen</button>}
              {deleting === i.id ? (
                <>
                  <button type="button" className="button danger" disabled={busy} onClick={() => change(() => post(`/api/inquiries/${i.id}/delete`))}>Ta bort för gott</button>
                  <button type="button" className="button quiet" onClick={() => setDeleting(undefined)}>Avbryt</button>
                </>
              ) : (
                <button type="button" className="button quiet" onClick={() => setDeleting(i.id)}>Ta bort</button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {inquiries?.length === shown && <button type="button" className="button quiet" onClick={() => run(() => load(shown + PAGE_SIZE))}>Visa fler</button>}
    </main>
  );
}

const isAddress = (contact: string) => /^[^\s@]+@[^\s@]+$/.test(contact);

/** An answer that an AI assistant suggests. Changes are only for sending: they are not saved. */
function Draft({ inquiry, draft }: { inquiry: Inquiry; draft: string }) {
  const id = useId();
  const [text, setText] = useState(draft);
  const [copied, setCopied] = useState(false);
  const subject = `Din förfrågan om ${inquiry.article_name}`;
  return (
    <div className="draft">
      <div className="with-help">
        <label htmlFor={id}>Förslag på svar</label>
        <Help about="Förslag på svar">
          Skrivet av en AI-assistent. Läs igenom det och kontrollera att det stämmer innan du skickar det. Det du ändrar här sparas inte i registret.
        </Help>
      </div>
      <textarea id={id} rows={8} value={text} onChange={(e) => { setText(e.target.value); setCopied(false); }} />
      <div className="actions">
        {isAddress(inquiry.contact) && (
          <a className="button" href={`mailto:${encodeURIComponent(inquiry.contact)}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(text.replaceAll('\n', '\r\n'))}`}>Öppna i mejlen</a>
        )}
        <button type="button" className="button quiet" onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true))}>{copied ? 'Kopierat' : 'Kopiera svaret'}</button>
      </div>
    </div>
  );
}

/** The customer writes either an address or a number. */
function Contact({ value }: { value: string }) {
  const number = value.replace(/[^\d+]/g, '');
  if (isAddress(value)) return <a href={`mailto:${encodeURIComponent(value)}`}>{value}</a>;
  if (/^[\d\s()+-]+$/.test(value) && number.length >= 6) return <a href={`tel:${number}`}>{value}</a>;
  return <>{value}</>;
}
