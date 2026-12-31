import { useEffect, useState } from 'react';
import { get, post, type AssistantConnection, type Assistants as Status } from './api';
import { formatTime } from './format';
import { Help } from './Tip';
import { ErrorText, useAction } from './ui';

const names: Record<string, string> = { claude: 'Claude', chatgpt: 'ChatGPT' };

/** How to let Claude or ChatGPT into the register, and which ones the user has let in. */
export function Assistants() {
  const [status, setStatus] = useState<Status>();
  const [copied, setCopied] = useState(false);
  const { busy, error, run } = useAction();

  const load = async () => setStatus(await get<Status>('/api/assistants'));
  useEffect(() => void run(load), []);

  const disconnect = (c: AssistantConnection) => run(async () => {
    await post(`/api/assistants/${c.id}/disconnect`);
    await load();
  });

  return (
    <main className="page">
      <h1>Claude och ChatGPT</h1>
      <p className="lead">
        Koppla din AI-assistent till registret. Sedan kan du be den leta efter delar och föreslå svar på kundernas förfrågningar.{' '}
        <Help about="Vad assistenten får göra">
          Den kan söka, läsa nya förfrågningar och spara förslag på svar. Den kan inte ändra artiklar eller antal, och inte skicka något till kunden.
          Den ser inte inköpspriser. Kundernas namn, telefonnummer och mejladresser ser den bara om de står i själva frågan.
        </Help>
      </p>
      <ErrorText>{error}</ErrorText>
      {status && (
        <>
          <ol className="steps">
            <li>
              <h2>Kopiera adressen</h2>
              <div className="actions">
                <input readOnly aria-label="Adress till registret" value={status.address} onFocus={(e) => e.target.select()} />
                <button type="button" className="button" onClick={() => void navigator.clipboard.writeText(status.address).then(() => setCopied(true))}>
                  {copied ? 'Kopierad' : 'Kopiera'}
                </button>
              </div>
            </li>
            <li>
              <h2>Lägg till den i din assistent</h2>
              <p><strong>ChatGPT:</strong> öppna chatgpt.com på en dator, inte i telefonen. Tryck på Plugins, sedan + och Add custom MCP server. Skriv Båtdelsbasen som namn och klistra in adressen. Välj OAuth om den frågar hur man loggar in. Tryck på Create as a plugin och sedan Connect. Du behöver ett konto som ni betalar för.</p>
              <p><strong>Claude:</strong> öppna claude.ai, välj Customize, Connectors och Add custom connector. Klistra in adressen. Frågar den om OAuth client väljer du Register automatically.</p>
            </li>
            <li>
              <h2>Säg ja</h2>
              <p>En sida från registret öppnas. Tryck på Godkänn med passkey, och gör som när du loggar in: ansikte, fingeravtryck eller PIN-kod.</p>
            </li>
            <li>
              <h2>Fråga</h2>
              <p>Skriv till exempel: ”Föreslå svar på de nya förfrågningarna i Båtdelsbasen.” Förslagen hamnar under Förfrågningar, där du läser, ändrar och skickar dem själv.</p>
            </li>
          </ol>
          <section className="section">
            <h2>Dina kopplingar</h2>
            {status.connections.length === 0 && <p>Du har inte kopplat någon assistent än.</p>}
            <ul className="stock">
              {status.connections.map((c) => (
                <li key={c.id}>
                  <span>
                    <strong>{names[c.app] ?? c.app}</strong><br />
                    <span className="hint">Kopplad {formatTime(c.created_at)}, använd senast omkring {formatTime(c.renewed_at)}</span>
                  </span>
                  <button type="button" className="link" disabled={busy} onClick={() => disconnect(c)}>Koppla från</button>
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </main>
  );
}
