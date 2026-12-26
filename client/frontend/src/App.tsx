import { useCallback, useEffect, useState } from 'react';
import { get, LOGGED_OUT, post, WEB, type ClientState, type User } from './api';
import { Articles } from './Articles';
import { Backup, BackupWarning } from './Backup';
import { Locations } from './Locations';
import { go, useRoute } from './route';
import { Staff } from './Staff';
import { ChooseServer, Login } from './Start';
import { ErrorText, useAction } from './ui';
import { WebBackup } from './WebBackup';
import { WebLogin } from './WebLogin';

const pages = { articles: 'Artiklar', locations: 'Lagerplatser', staff: 'Personal', backup: 'Backup' };
type Page = keyof typeof pages;

export function App() {
  const [state, setState] = useState<ClientState>();
  const [changingServer, setChangingServer] = useState(false);

  const refresh = useCallback(() => {
    void get<ClientState>('/client/state').then(setState);
  }, []);
  useEffect(refresh, [refresh]);
  useEffect(() => {
    const loggedOut = () => setState((s) => s && { ...s, logged_in: false });
    window.addEventListener(LOGGED_OUT, loggedOut);
    return () => window.removeEventListener(LOGGED_OUT, loggedOut);
  }, []);

  if (!state) return null;
  if (WEB) return state.logged_in ? <Register onLoggedOut={refresh} /> : <WebLogin onDone={refresh} />;
  if (!state.server || changingServer) {
    return (
      <ChooseServer
        current={state.server}
        onDone={(next) => {
          setState(next);
          setChangingServer(false);
        }}
      />
    );
  }
  if (!state.logged_in) return <Login server={state.server} onDone={setState} onChangeServer={() => setChangingServer(true)} />;
  return <Register onLoggedOut={refresh} />;
}

function Register({ onLoggedOut }: { onLoggedOut: () => void }) {
  const [first = ''] = useRoute();
  const page = first in pages ? (first as Page) : 'articles';
  const [me, setMe] = useState<User>();
  const { error, run } = useAction();

  useEffect(() => {
    void run(async () => setMe(await get<User>('/api/me')));
    // Once: the session belongs to one person.
  }, []);

  return (
    <div className="shell">
      <header className="top">
        <strong className="brand">Båtdelsbasen</strong>
        <nav aria-label="Huvudmeny">
          {(Object.keys(pages) as Page[]).map((key) => (
            <button key={key} type="button" aria-current={page === key ? 'page' : undefined} onClick={() => go(key)}>
              {pages[key]}
            </button>
          ))}
        </nav>
        <span className="me">{me?.name}</span>
        <button
          type="button"
          onClick={() => run(async () => {
            await post('/client/logout');
            onLoggedOut();
          })}
        >
          Logga ut
        </button>
      </header>
      <ErrorText>{error}</ErrorText>
      {!WEB && <BackupWarning onOpen={() => go('backup')} />}
      {page === 'articles' && <Articles />}
      {page === 'locations' && <Locations />}
      {page === 'staff' && <Staff />}
      {page === 'backup' && (WEB ? <WebBackup /> : <Backup />)}
    </div>
  );
}
