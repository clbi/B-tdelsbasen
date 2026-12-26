import { useState, type FormEvent } from 'react';
import { ApiError, sendInquiry, type Article } from './api';
import { firm } from './firm';

const call = `Ring oss på ${firm.phone} i stället.`;
const errors: Record<string, string> = {
  invalid: 'Något av fälten är tomt eller för långt.',
  not_found: `Delen finns inte här längre. ${call}`,
  too_many: `Vi får ovanligt många förfrågningar just nu. ${call}`,
};

export function AskForm({ article }: { article: Article }) {
  const [state, setState] = useState<'open' | 'sending' | 'sent'>('open');
  const [error, setError] = useState('');

  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fields = Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>;
    if (!/@|(\d.*){6}/.test(fields.contact ?? '')) {
      setError('Skriv ett telefonnummer eller en mejladress, så att vi kan svara.');
      return;
    }
    setState('sending');
    setError('');
    try {
      await sendInquiry(article.id, fields);
      setState('sent');
    } catch (err) {
      setError((err instanceof ApiError && errors[err.code]) || `Förfrågan gick inte att skicka. Försök igen, eller ring ${firm.phone}.`);
      setState('open');
    }
  }

  if (state === 'sent') {
    return (
      <section className="ask" role="status">
        <h2>Tack, vi har fått din förfrågan</h2>
        <p>Vi hör av oss så snart vi kan. Delen är inte reserverad förrän vi har svarat.</p>
      </section>
    );
  }
  return (
    <section className="ask">
      <h2>Vill du ha den?</h2>
      <p>Skicka en förfrågan, så svarar vi om den passar din båt och när du kan hämta den. Du förbinder dig inte till något.</p>
      <form onSubmit={send}>
        <label>Namn <input name="name" required maxLength={100} autoComplete="name" /></label>
        <label>Telefon eller mejl <input name="contact" required maxLength={200} /></label>
        <label>Meddelande <textarea name="message" rows={4} maxLength={2000} placeholder="Till exempel vilken motor och årsmodell du har" /></label>
        {/* Nobody sees this. Programs that send spam fill it in, and the server then ignores them. */}
        <label hidden>Webbplats <input name="website" tabIndex={-1} autoComplete="off" /></label>
        {error && <p className="error" role="alert">{error}</p>}
        <button className="button" disabled={state === 'sending'}>{state === 'sending' ? 'Skickar' : 'Skicka förfrågan'}</button>
        <p className="muted">Vi använder uppgifterna bara för att svara dig, och tar bort dem ur registret senast 90 dagar efter att ärendet är avslutat. I våra säkerhetskopior kan de finnas kvar längre.</p>
      </form>
      <p>Hellre prata? <a href={firm.phoneLink}>Ring {firm.phone}</a>.</p>
    </section>
  );
}
