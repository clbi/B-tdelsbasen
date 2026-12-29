import { useState } from 'react';
import { download } from './api';
import { formatDay } from './format';
import { TipButton } from './Tip';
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
      <TipButton
        tip="Sparar hela registret i en Excelfil, även det som sökningen döljer. Varje plats som en artikel ligger på får en egen rad. Det du ändrar i filen ändras inte här förrän du importerar den."
        className="button quiet"
        disabled={busy}
        onClick={save}
      >
        {busy ? 'Hämtar…' : 'Exportera till Excel'}
      </TipButton>
      <ErrorText>{error}</ErrorText>
      {saved && <p className="hint" role="status">Hela registret är sparat som {saved}, oftast i mappen Hämtade filer. Inköpspriserna är med, så tänk på vem du skickar filen till. Det du ändrar i filen ändras inte här förrän du läser in den under Inställningar, Importera från Excel.</p>}
    </>
  );
}
