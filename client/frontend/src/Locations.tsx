import { useEffect, useState } from 'react';
import { get, post, put, type Location } from './api';
import { ErrorText, hasMouse, TextField, useAction } from './ui';

export function Locations() {
  const [locations, setLocations] = useState<Location[]>();
  const [editing, setEditing] = useState<Location>();
  const [deleting, setDeleting] = useState<number>();
  const { busy, error, run } = useAction();

  const fetchAll = async () => setLocations(await get<Location[]>('/api/locations'));
  const load = () => run(fetchAll);
  useEffect(() => void load(), []);

  const remove = (l: Location) =>
    run(async () => {
      try {
        await post(`/api/locations/${l.id}/delete`);
        if (editing?.id === l.id) setEditing(undefined);
      } finally {
        setDeleting(undefined);
        await fetchAll(); // also when a colleague has just put something there
      }
    });
  const counted = locations?.some((l) => l.quantity !== undefined);

  return (
    <main className="page">
      <h1>Lagerplatser</h1>
      <p className="lead">
        En lagerplats är ett ställe där delar ligger: en hylla, en låda eller servicebussen. Skriv samma kod på en lapp på platsen.
        {counted && ' En plats som är tom kan du ta bort.'}
      </p>
      <LocationForm
        key={editing?.id ?? 'new'}
        location={editing}
        onDone={() => {
          setEditing(undefined);
          void load();
        }}
      />
      <ErrorText>{error}</ErrorText>
      {locations?.length === 0 && <p className="empty">Inga lagerplatser än. Lägg upp hyllor och lådor med en kod var.</p>}
      {!!locations?.length && (
        <table className="cards locations">
          <thead><tr><th>Kod</th><th>Namn</th>{counted && <th className="number">Antal delar</th>}<th /></tr></thead>
          <tbody>
            {locations.map((l) =>
              deleting === l.id ? (
                <tr key={l.id}>
                  <td className="wide" colSpan={4}>
                    <div className="notice in-row" role="alertdialog" aria-label={`Ta bort ${l.code}`}>
                      <p><strong>Ta bort lagerplatsen {l.code}?</strong> Den går inte att välja längre, men står kvar i delarnas historik. Lägger du upp samma kod igen kommer platsen tillbaka.</p>
                      <div className="actions">
                        <button type="button" className="button danger" disabled={busy} onClick={() => void remove(l)}>Ja, ta bort</button>
                        <button type="button" className="button quiet" disabled={busy} onClick={() => setDeleting(undefined)}>Avbryt</button>
                      </div>
                    </div>
                  </td>
                </tr>
              ) : (
                <tr key={l.id}>
                  <td>{l.code}</td>
                  <td>{l.name}</td>
                  {counted && <td className="number" data-label="Antal delar">{l.quantity}</td>}
                  <td className="number">
                    {l.quantity === 0 && <button type="button" className="link" aria-label={`Ta bort ${l.code}`} onClick={() => setDeleting(l.id)}>Ta bort</button>}
                    <button type="button" className="link" onClick={() => setEditing(l)}>Ändra</button>
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      )}
    </main>
  );
}

function LocationForm({ location, onDone }: { location?: Location; onDone: () => void }) {
  const [code, setCode] = useState(location?.code ?? '');
  const [name, setName] = useState(location?.name ?? '');
  const { busy, error, submit } = useAction();
  async function save() {
    if (location) {
      await put(`/api/locations/${location.id}`, { code, name });
    } else {
      await post('/api/locations', { code, name });
      setCode('');
      setName('');
    }
    onDone();
  }
  return (
    <form className="inline-form" onSubmit={submit(save)}>
      <h2>{location ? `Ändra ${location.code}` : 'Ny lagerplats'}</h2>
      <TextField label="Kod" value={code} onChange={setCode} help="Kort och lätt att läsa på en lapp, till exempel A1. Varje kod kan bara finnas en gång." required autoFocus={hasMouse} />
      <TextField label="Namn, frivilligt" value={name} onChange={setName} help="Beskriv var platsen är, till exempel Hylla vid dörren." />
      <button className="button" disabled={busy}>{location ? 'Spara' : 'Lägg till'}</button>
      {location && <button type="button" className="button quiet" onClick={onDone}>Avbryt</button>}
      <ErrorText>{error}</ErrorText>
    </form>
  );
}
