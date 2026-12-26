import { useEffect, useState } from 'react';
import { get, post, put, type MailStatus } from './api';
import { Help } from './Tip';
import { ErrorText, Field, TextField, useAction } from './ui';

/** How the firm is mailed about inquiries. The server never sends the key back. */
export function Mail() {
  const [status, setStatus] = useState<MailStatus>();
  const [key, setKey] = useState('');
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [done, setDone] = useState('');
  const { busy, error, run, submit } = useAction();

  const show = (next: MailStatus) => {
    setStatus(next);
    setFrom(next.from);
    setTo(next.to);
  };
  useEffect(() => {
    void run(async () => show(await get<MailStatus>('/api/mail')));
    // Once, when the page opens.
  }, []);

  return (
    <main className="page">
      <h1>Mejl</h1>
      <p className="lead">
        Registret kan mejla er när en kund skickar en förfrågan. Mejlen går genom tjänsten Resend, och därifrån behövs en API-nyckel.{' '}
        <Help about="API-nyckeln">
          Skapa den på resend.com under API Keys. Den behöver bara få skicka mejl (Sending access). Nyckeln sparas på servern och följer inte med i backupen.
        </Help>
      </p>
      {status && (
        <>
          <p>{status.ready ? <><strong>Mejlen är inställda.</strong> De skickas till {status.to}.</> : <strong>Mejlen är inte inställda än.</strong>}</p>
          <form
            className="section mail-form"
            onSubmit={submit(async () => {
              setDone('');
              show(await put<MailStatus>('/api/mail', { api_key: key, from, to }));
              setKey('');
              setDone('Sparat, och Resend svarar. Skicka ett provmejl för att se att det kommer fram.');
            })}
          >
            <Field
              label="API-nyckel från Resend"
              hint={status.key_saved ? 'En nyckel är inlagd. Den går inte att visa. Lämna rutan tom för att behålla den.' : 'Börjar med re_. Den går inte att visa efter att du har sparat.'}
            >
              {(id) => (
                <input id={id} type="password" value={key} required={!status.key_saved} autoComplete="new-password" autoCapitalize="none" spellCheck={false} onChange={(e) => setKey(e.target.value)} />
              )}
            </Field>
            <TextField label="Skicka från" value={from} onChange={setFrom} inputMode="email" hint="Adressens domän måste vara verifierad hos Resend." required />
            <TextField label="Skicka till" value={to} onChange={setTo} inputMode="email" hint="Hit kommer mejlen om nya förfrågningar." required />
            <p className="hint">Nya förfrågningar från de senaste tre dagarna mejlas inom en minut efter att du har sparat.</p>
            <div className="actions">
              <button className="button" disabled={busy}>{busy ? 'Vänta' : 'Spara'}</button>
              {status.ready && (
                <button type="button" className="button quiet" disabled={busy} onClick={() => run(async () => {
                  setDone('');
                  await post('/api/mail/test');
                  setDone(`Provmejlet är skickat till ${status.to}. Titta i skräpposten om det inte syns.`);
                })}>
                  Skicka provmejl
                </button>
              )}
            </div>
          </form>
        </>
      )}
      <ErrorText>{error}</ErrorText>
      {done && <p role="status">{done}</p>}
    </main>
  );
}
