import { useEffect, useState } from 'react';
import { get, post, type Drive } from './api';
import { formatSize } from './format';
import { ErrorText, useAction } from './ui';

const driveName = (d: Drive) => `${d.name || 'USB-minne'} (${d.path.replace(/\\$/, '')})`;

export function Backup() {
  const [drives, setDrives] = useState<Drive[]>();
  const [chosen, setChosen] = useState('');
  const [saved, setSaved] = useState<{ file: string; drive: string }>();
  const { busy, error, run } = useAction();

  // Looks again every other second, so that the drive shows up when it is plugged in.
  useEffect(() => {
    let stopped = false;
    let timer: number | undefined;
    const look = async () => {
      const found = await get<Drive[]>('/client/drives').catch(() => []);
      if (stopped) return;
      setDrives(found);
      timer = window.setTimeout(look, 2000);
    };
    void look();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, []);

  const drive = drives?.find((d) => d.path === chosen) ?? drives?.[0];

  const save = (to: Drive) => run(async () => {
    setSaved(undefined);
    const { file } = await post<{ file: string }>('/client/backup', { path: to.path });
    setSaved({ file, drive: driveName(to) });
  });

  return (
    <main className="page">
      <h1>Backup</h1>
      <p className="lead">
        En backup är en kopia av hela registret. Det här är den enda kopian som finns, så gör en i veckan och efter varje inventering.
      </p>
      <ol className="steps">
        <li>
          <h2>Sätt i ett USB-minne</h2>
          {drive ? (
            <>
              <p role="status">Hittade {drives?.length === 1 ? driveName(drive) : `${drives?.length} USB-minnen`}.</p>
              {drives!.length > 1 && (
                <select aria-label="USB-minne" value={drive.path} disabled={busy} onChange={(e) => setChosen(e.target.value)}>
                  {drives!.map((d) => <option key={d.path} value={d.path}>{driveName(d)}, {formatSize(d.free)} ledigt</option>)}
                </select>
              )}
            </>
          ) : (
            <p role="status">{drives ? 'Inget USB-minne hittat än. Det syns här några sekunder efter att du har satt i det.' : 'Letar efter USB-minne.'}</p>
          )}
          <p className="hint">Det som redan finns på minnet ligger kvar.</p>
        </li>
        <li>
          <h2>Spara kopian</h2>
          <button type="button" className="button" disabled={!drive || busy} onClick={() => drive && save(drive)}>
            {busy ? 'Sparar' : 'Spara backup'}
          </button>
          {busy && <p role="status">Låt minnet sitta i tills det står att backupen är klar.</p>}
          <ErrorText>{error}</ErrorText>
          {saved && (
            <div className="notice" role="status">
              <p><strong>Backupen är klar.</strong> Kopian är kontrollerad och heter {saved.file} på {saved.drive}.</p>
            </div>
          )}
        </li>
        <li>
          <h2>Ta ut minnet och göm det</h2>
          <p>Lägg det på ett annat ställe än datorn, gärna inlåst. Den som hittar minnet kan läsa priser, inköpspriser och namn på personalen.</p>
        </li>
      </ol>
      <section className="section">
        <h2>Om registret försvinner</h2>
        <p>
          Lämna USB-minnet till den som sköter servern, som kan läsa tillbaka allt från den dag då kopian gjordes: delar, lagerplatser,
          antal, historik och personal. Alla får skapa nya passkeys, eftersom inloggningar inte sparas på minnet.
        </p>
      </section>
    </main>
  );
}
