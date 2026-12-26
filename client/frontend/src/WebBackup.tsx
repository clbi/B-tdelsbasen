import { useState } from 'react';
import { download } from './api';
import { backupName } from './format';
import { ErrorText, useAction } from './ui';

/** A browser can't find USB drives or save by itself every day, so it only offers the file. */
export function WebBackup() {
  const [saved, setSaved] = useState('');
  const { busy, error, run } = useAction();
  return (
    <main className="page">
      <h1>Backup</h1>
      <p className="lead">
        Backup till USB-minne gör du i Windowsprogrammet. Det sparar också en ny kopia varje dag, och det kan inte webbläsaren göra.
      </p>
      <section className="section">
        <h2>Hämta en kopia hit</h2>
        <p>
          Behöver du en kopia nu kan du hämta den som en fil. Spara den på en dator eller ett USB-minne som bara firman kommer åt.
          Den som har filen kan läsa priser, inköpspriser, namn på personalen och kunders namn, kontaktuppgifter och frågor.
        </p>
        <div className="actions">
          <button type="button" className="button" disabled={busy} onClick={() => run(async () => {
            setSaved('');
            const name = backupName(new Date());
            await download('/api/backup', name);
            setSaved(name);
          })}>
            {busy ? 'Hämtar' : 'Hämta backup'}
          </button>
        </div>
        <ErrorText>{error}</ErrorText>
        {saved && <p role="status">Kopian är hämtad och heter {saved}. Kontrollera att den finns bland dina hämtade filer.</p>}
      </section>
    </main>
  );
}
