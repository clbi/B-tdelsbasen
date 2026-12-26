import { useId } from 'react';
import { go } from './route';

export type Setting = { page: string; label: string; tip: string };

/** The pages that are seldom needed. On narrow screens also who is logged in, which the menu has no room for. */
export function Settings({ items, name, onLogout }: { items: Setting[]; name?: string; onLogout: () => void }) {
  const id = useId();
  return (
    <main className="page">
      <h1>Inställningar</h1>
      <ul className="settings">
        {items.map(({ page, label, tip }) => (
          <li key={page}>
            <button type="button" aria-labelledby={`${id}${page}`} aria-describedby={`${id}${page}-tip`} onClick={() => go(page)}>
              <strong id={`${id}${page}`}>{label}</strong>
              <span id={`${id}${page}-tip`} className="hint">{tip}</span>
            </button>
          </li>
        ))}
      </ul>
      <div className="account">
        <p>Inloggad som <strong>{name}</strong></p>
        <button type="button" className="button quiet" onClick={onLogout}>Logga ut</button>
      </div>
    </main>
  );
}
