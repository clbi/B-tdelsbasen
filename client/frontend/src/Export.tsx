import { useState } from 'react';
import { download } from './api';
import { formatDay } from './format';
import { ErrorText, useAction } from './ui';

/** Saves the whole register as an Excel file, whatever the list is showing. */
export function ExportButton() {
  const [saved, setSaved] = useState('');
  const { busy, error, run } = useAction();

  const save = () => run(async () => {
    setSaved('');
    const name = `Batdelsbasen ${formatDay(new Date())}.xlsx`;
    await download('/api/export', name);
    setSaved(name);
  });

  return (
    <>
      <button type="button" className="button quiet" disabled={busy} onClick={save}>
        {busy ? 'Hämtar…' : 'Exportera till Excel'}
      </button>
      <ErrorText>{error}</ErrorText>
      {saved && <p className="hint" role="status">Hela registret är sparat som {saved}, oftast i mappen Hämtade filer.</p>}
    </>
  );
}
