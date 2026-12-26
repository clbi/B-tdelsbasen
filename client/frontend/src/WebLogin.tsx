import { post } from './api';
import { ErrorText, useAction } from './ui';

type Ceremony = { id: string; options: PublicKeyCredentialRequestOptionsJSON };

async function usePasskey() {
  const { id, options } = await post<Ceremony>('/api/passkeys/login/begin');
  const credential = await navigator.credentials.get({
    publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
  });
  await post('/client/login', { ceremony_id: id, credential: (credential as PublicKeyCredential).toJSON() });
}

/** Logs in on the page itself, where the Windows client has to go through a browser. */
export function WebLogin({ onDone }: { onDone: () => void }) {
  const { busy, error, run } = useAction();
  const supported = 'PublicKeyCredential' in window && 'parseRequestOptionsFromJSON' in PublicKeyCredential;
  return (
    <main className="start">
      <div>
        <h1>Båtdelsbasen</h1>
        {supported ? (
          <>
            <p>Logga in med ansikte, fingeravtryck eller PIN.</p>
            <ErrorText>{error}</ErrorText>
            <button className="button" type="button" disabled={busy} autoFocus onClick={() => run(async () => {
              await usePasskey();
              onDone();
            })}>
              {busy ? 'Väntar på din passkey…' : 'Logga in'}
            </button>
            <p className="server">
              Första gången på den här enheten? Be en kollega om en länk. Den finns under Inställningar, Personal, Länk till ny enhet.
            </p>
          </>
        ) : (
          <p>Webbläsaren stöder inte passkeys. Uppdatera den, eller använd Safari, Chrome eller Edge.</p>
        )}
      </div>
    </main>
  );
}
