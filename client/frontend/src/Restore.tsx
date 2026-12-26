import { useState } from 'react';
import { get, post, type Drive, type SavedBackup } from './api';
import { formatTime } from './format';
import { ErrorText, Field, useAction } from './ui';

/** Replaces the register with a backup, in steps that are hard to take by mistake. */
export function Restore({ drive }: { drive?: Drive }) {
  const [backups, setBackups] = useState<SavedBackup[]>();
  const [file, setFile] = useState('');
  const [confirming, setConfirming] = useState(false);
  const [done, setDone] = useState<{ from: string; undo: string }>();
  const { busy, error, run } = useAction();

  const chosen = backups?.find((b) => b.file === file);
  const close = () => {
    setBackups(undefined);
    setConfirming(false);
  };

  const open = (from: Drive) => run(async () => {
    setDone(undefined);
    const found = await get<SavedBackup[]>(`/client/backups?path=${encodeURIComponent(from.path)}`);
    setBackups(found);
    setFile(found[0]?.file ?? '');
  });

  const restore = (from: Drive, backup: SavedBackup) => run(async () => {
    const { undo_file } = await post<{ undo_file: string }>('/client/restore', { path: from.path, file: backup.file });
    setDone({ from: backup.saved_at, undo: undo_file });
    close();
  });

  return (
    <section className="section">
      <h2>Läs tillbaka en backup</h2>
      <p>Använd det här om registret har försvunnit eller blivit fel. Då byts hela registret ut mot en kopia från USB-minnet.</p>
      <p className="hint">
        Har servern gått sönder? Be den som sköter servern att starta en ny och lägga upp ett konto åt dig. Logga in och läs sedan
        tillbaka kopian här. Dina kolleger får nya länkar under Inställningar, Personal.
      </p>
      {!backups && (
        <div className="actions">
          <button type="button" className="button quiet" disabled={!drive?.last_backup || busy} onClick={() => drive && open(drive)}>
            Välj en backup
          </button>
          {!drive?.last_backup && <span className="hint">Sätt i ett USB-minne som har en backup.</span>}
        </div>
      )}
      {backups && !confirming && (
        <>
          <Field label="Backup från">
            {(id) => (
              <select id={id} value={file} onChange={(e) => setFile(e.target.value)}>
                {backups.map((b) => <option key={b.file} value={b.file}>{formatTime(b.saved_at)}</option>)}
              </select>
            )}
          </Field>
          <div className="actions">
            <button type="button" className="button" disabled={!chosen} onClick={() => setConfirming(true)}>Fortsätt</button>
            <button type="button" className="button quiet" onClick={close}>Avbryt</button>
          </div>
        </>
      )}
      {confirming && drive && chosen && (
        <div className="notice" role="alertdialog" aria-label="Byt ut registret">
          <p>
            <strong>Registret blir som det var {formatTime(chosen.saved_at)}, för alla i personalen.</strong> Delar, antal och priser som
            har ändrats efter det försvinner. Konton och inloggningar påverkas inte.
          </p>
          <p>Först sparas registret som det är nu på USB-minnet, så att du kan ångra dig.</p>
          <div className="actions">
            <button type="button" className="button danger" disabled={busy} onClick={() => restore(drive, chosen)}>
              {busy ? 'Byter ut' : 'Byt ut registret'}
            </button>
            <button type="button" className="button quiet" disabled={busy} onClick={close}>Avbryt</button>
          </div>
          {busy && <p role="status">Låt minnet sitta i och programmet vara öppet tills det är klart.</p>}
        </div>
      )}
      <ErrorText>{error}</ErrorText>
      {done && (
        <div className="notice" role="status">
          <p>
            <strong>Registret är återläst.</strong> Det är nu som det var {formatTime(done.from)}. Vill du ångra dig läser du tillbaka
            den nyaste kopian på minnet, {done.undo}.
          </p>
        </div>
      )}
    </section>
  );
}
