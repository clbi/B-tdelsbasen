import { useState } from 'react';
import { post, put, type ClientState } from './api';
import { Help } from './Tip';
import { ErrorText, TextField, useAction } from './ui';

/** Suggested on a new computer. Changing it here does not move computers that are already connected. */
const FIRM_SERVER = 'sm.tootit.se';

export function ChooseServer({ current, onDone }: { current: string; onDone: (state: ClientState) => void }) {
  const [server, setServer] = useState(current || FIRM_SERVER);
  const { busy, error, submit } = useAction();
  return (
    <main className="start">
      <form onSubmit={submit(async () => onDone(await put<ClientState>('/client/server', { server })))}>
        <h1>Båtdelsbasen</h1>
        <p>Här är adressen till firmans register. Tryck på Anslut om du inte har fått en annan. Du behöver bara göra det en gång på den här datorn.</p>
        <TextField label="Adress" value={server} onChange={setServer} inputMode="url" required autoFocus />
        <ErrorText>{error}</ErrorText>
        <button className="button" disabled={busy}>{busy ? 'Ansluter…' : 'Anslut'}</button>
      </form>
    </main>
  );
}

export function Login(props: { server: string; version?: string; onDone: (state: ClientState) => void; onChangeServer: () => void }) {
  const { busy, error, run } = useAction();
  return (
    <main className="start">
      <div>
        <h1>Båtdelsbasen</h1>
        <p>
          {busy ? 'Fortsätt i webbläsaren och kom sedan tillbaka hit.' : 'Webbläsaren öppnas, och där loggar du in med ansikte, fingeravtryck eller PIN-kod.'}{' '}
          <Help about="Inloggning">
            Inloggningen kallas passkey och ersätter lösenord. Du skapar den en gång, med länken du får av en kollega. Har du ingen
            länk ber du en kollega om en. Den finns under Inställningar, Personal.
          </Help>
        </p>
        <ErrorText>{error}</ErrorText>
        <button className="button" type="button" disabled={busy} autoFocus onClick={() => run(async () => props.onDone(await post<ClientState>('/client/login')))}>
          {busy ? 'Väntar på webbläsaren…' : 'Logga in'}
        </button>
        {busy ? (
          <button className="button quiet" type="button" onClick={() => void post('/client/login/cancel')}>Avbryt</button>
        ) : (
          <p className="server">
            {props.server} <button type="button" className="link" onClick={props.onChangeServer}>Byt adress</button>
          </p>
        )}
        {props.version && <p className="hint">Version {props.version}</p>}
      </div>
    </main>
  );
}
