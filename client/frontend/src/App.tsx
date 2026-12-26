import { useCallback, useEffect, useState } from 'react';
import { get, LOGGED_OUT, post, WEB, type ClientState, type User } from './api';
import { Articles } from './Articles';
import { Backup, BackupWarning } from './Backup';
import { Inquiries } from './Inquiries';
import { Locations } from './Locations';
import { Mail } from './Mail';
import { go, useRoute } from './route';
import { Staff } from './Staff';
import { ChooseServer, Login } from './Start';
import { Statistics } from './Statistics';
import { TipButton } from './Tip';
import { ErrorText, useAction } from './ui';
import { UpdateNotice } from './Update';
import { WebBackup } from './WebBackup';
import { WebLogin } from './WebLogin';

const pages = {
  articles: { label: 'Artiklar', tip: 'Sök delar, se var de ligger och ändra antal och pris.' },
  locations: { label: 'Lagerplatser', tip: 'Hyllor, lådor och andra ställen där delar ligger.' },
  inquiries: { label: 'Förfrågningar', tip: 'Frågor från kunder på webben. Siffran visar hur många som är nya.' },
  mail: { label: 'Mejl', tip: 'Få ett mejl när en kund skickar en förfrågan.' },
  statistics: { label: 'Statistik', tip: 'Vad lagret är värt och vad ni har sålt för.' },
  staff: { label: 'Personal', tip: 'Vilka som kan logga in. Här lägger du till en kollega.' },
  backup: { label: 'Backup', tip: WEB ? 'Hämta en kopia av hela registret som en fil.' : 'Spara en kopia av hela registret på ett USB-minne.' },
};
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
  if (!state.logged_in) return <Login server={state.server} version={state.version} onDone={setState} onChangeServer={() => setChangingServer(true)} />;
  return <Register version={state.version} onLoggedOut={refresh} />;
}

function Register({ version, onLoggedOut }: { version?: string; onLoggedOut: () => void }) {
  const [first = ''] = useRoute();
  const page = first in pages ? (first as Page) : 'articles';
  const [me, setMe] = useState<User>();
  const [newInquiries, setNewInquiries] = useState(0);
  const { error, run } = useAction();

  const countInquiries = useCallback(() => {
    // Not worth an error message: the number is looked up again soon.
    get<{ new: number }>('/api/inquiries/count').then((count) => setNewInquiries(count.new), () => {});
  }, []);
  useEffect(() => {
    countInquiries();
    const timer = setInterval(countInquiries, 60_000);
    return () => clearInterval(timer);
  }, [countInquiries]);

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
            <TipButton key={key} tip={pages[key].tip} aria-current={page === key ? 'page' : undefined} onClick={() => go(key)}>
              {pages[key].label}{key === 'inquiries' && newInquiries > 0 && ` (${newInquiries})`}
            </TipButton>
          ))}
        </nav>
        <span className="me">{me?.name}</span>
        <TipButton
          tip="Loggar ut dig från den här datorn. Inget i registret ändras."
          onClick={() => run(async () => {
            await post('/client/logout');
            onLoggedOut();
          })}
        >
          Logga ut
        </TipButton>
      </header>
      <ErrorText>{error}</ErrorText>
      {!WEB && <UpdateNotice />}
      {!WEB && <BackupWarning onOpen={() => go('backup')} />}
      {page === 'articles' && <Articles />}
      {page === 'locations' && <Locations />}
      {page === 'inquiries' && <Inquiries onChanged={countInquiries} />}
      {page === 'mail' && <Mail />}
      {page === 'statistics' && <Statistics />}
      {page === 'staff' && <Staff />}
      {page === 'backup' && (WEB ? <WebBackup /> : <Backup />)}
    </div>
  );
}
