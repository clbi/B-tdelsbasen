import { useEffect, useState } from 'react';
import { get, post, type Invited, type User } from './api';
import { Help, TipButton } from './Tip';
import { ErrorText, TextField, useAction } from './ui';

export function Staff() {
  const [users, setUsers] = useState<User[]>();
  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [invited, setInvited] = useState<Invited>();
  const [resetting, setResetting] = useState<User>();
  const { busy, error, run, submit } = useAction();

  const load = async () => setUsers(await get<User[]>('/api/users'));
  useEffect(() => void run(load), []);

  const invite = (path: string, body?: unknown) => async () => {
    setInvited(undefined);
    setInvited(await post<Invited>(path, body));
    setResetting(undefined);
    await load();
  };

  return (
    <main className="page">
      <h1>Personal</h1>
      <p className="lead">Alla här kan logga in och ändra i registret. När du lägger till en kollega får du en länk att skicka till personen.</p>
      <form
        className="inline-form"
        onSubmit={submit(async () => {
          await invite('/api/users', { username, name })();
          setUsername('');
          setName('');
        })}
      >
        <h2>Ny kollega</h2>
        <TextField label="Namn" value={name} onChange={setName} help="För- och efternamn. Det syns i historiken när personen ändrar något." required />
        <TextField label="Kortnamn" value={username} onChange={setUsername} help="Ett kort namn på kontot, till exempel anna. Två personer kan inte ha samma." required />
        <button className="button" disabled={busy}>Lägg till</button>
      </form>
      <ErrorText>{error}</ErrorText>
      {invited && <InviteLink key={invited.invite_url} invited={invited} />}
      {resetting && (
        <div className="notice" role="alertdialog" aria-label="Återställ konto">
          <p>
            Återställ {resetting.name}? Alla enheter loggas ut och deras passkeys slutar fungera. Du får en ny länk att skicka.
          </p>
          <div className="actions">
            <button type="button" className="button danger" disabled={busy} onClick={() => run(invite(`/api/users/${resetting.id}/reset`))}>Återställ</button>
            <button type="button" className="button quiet" onClick={() => setResetting(undefined)}>Avbryt</button>
          </div>
        </div>
      )}
      {!!users?.length && (
        <table className="cards">
          <thead><tr><th>Namn</th><th>Kortnamn</th><th>Passkeys <Help about="Passkeys">En passkey är inloggningen med ansikte, fingeravtryck eller PIN-kod. Siffran visar hur många personen har skapat. ”Ingen än” betyder att länken inte har använts.</Help></th><th /></tr></thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id}>
                <td>{u.name}</td>
                <td data-label="Kortnamn">{u.username}</td>
                <td data-label="Passkeys">{u.passkeys || 'Ingen än'}</td>
                <td className="number">
                  <TipButton tip="Ger en länk så att personen kan logga in från en dator eller telefon till. De gamla fortsätter att fungera." className="link" disabled={busy} onClick={() => run(invite(`/api/users/${u.id}/invite`))}>Länk till ny enhet</TipButton>{' '}
                  <TipButton tip="Spärrar personens alla enheter och ger en ny länk. Du får bekräfta först." className="link" disabled={busy} onClick={() => setResetting(u)}>Tappad enhet</TipButton>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </main>
  );
}

function InviteLink({ invited }: { invited: Invited }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="notice" role="status">
      <p>Skicka länken till {invited.user.name}, som öppnar den på enheten den ska logga in från. Den fungerar en gång, inom 24 timmar.</p>
      <div className="actions">
        <input readOnly aria-label="Engångslänk" value={invited.invite_url} onFocus={(e) => e.target.select()} />
        <button type="button" className="button" onClick={() => void navigator.clipboard.writeText(invited.invite_url).then(() => setCopied(true))}>
          {copied ? 'Kopierad' : 'Kopiera'}
        </button>
      </div>
    </div>
  );
}
