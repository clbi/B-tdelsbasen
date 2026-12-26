import { useCallback, useEffect, useState } from 'react';
import { get, LOGGED_OUT, post, type ClientState, type User } from './api';
import { Articles } from './Articles';
import { Backup, BackupWarning } from './Backup';
import { Locations } from './Locations';
import { Staff } from './Staff';
import { ChooseServer, Login } from './Start';
import { ErrorText, useAction } from './ui';
import { UpdateNotice } from './Update';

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
  if (!state.logged_in) return <Login server={state.server} version={state.version} onDone={setState} onChangeServer={() => setChangingServer(true)} />;
  return <Register version={state.version} onLoggedOut={refresh} />;
}

function Register({ version, onLoggedOut }: { version?: string; onLoggedOut: () => void }) {
  const [page, setPage] = useState<Page>('articles');
  const [me, setMe] = useState<User>();
  const { error, run } = useAction();

  useEffect(() => {
    void run(async () => setMe(await get<User>('/api/me')));
    // Once: the session belongs to one person.
  }, []);

  return (
    <div className="shell">
      <header className="top">
        <strong className="brand" title={version && `Version ${version}`}>Båtdelsbasen</strong>
        <nav aria-label="Huvudmeny">
          {(Object.keys(pages) as Page[]).map((key) => (
            <button key={key} type="button" aria-current={page === key ? 'page' : undefined} onClick={() => setPage(key)}>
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
      <UpdateNotice />
      <BackupWarning onOpen={() => setPage('backup')} />
      {page === 'articles' && <Articles />}
      {page === 'locations' && <Locations />}
      {page === 'staff' && <Staff />}
      {page === 'backup' && <Backup />}
    </div>
  );
}
