import { useCallback, useEffect, useState } from 'react';
import { get, LOGGED_OUT, post, WEB, type ClientState, type User } from './api';
import { Articles } from './Articles';
import { Assistants } from './Assistants';
import { Backup, BackupWarning } from './Backup';
import { Import } from './Import';
import { Inquiries } from './Inquiries';
import { Locations } from './Locations';
import { Mail } from './Mail';
import { go, useRoute } from './route';
import { Settings } from './Settings';
import { Staff } from './Staff';
import { ChooseServer, Login } from './Start';
import { Statistics } from './Statistics';
import { TipButton } from './Tip';
import { ErrorText, useAction } from './ui';
import { UpdateAtStart, UpdateNotice } from './Update';
import { WebBackup } from './WebBackup';
import { WebLogin } from './WebLogin';

const pages = {
  articles: { label: 'Artiklar', tip: 'Sök delar, se var de ligger och ändra antal och pris.' },
  locations: { label: 'Lagerplatser', tip: 'Hyllor, lådor och andra ställen där delar ligger.' },
  inquiries: { label: 'Förfrågningar', tip: 'Frågor från kunder på webben. Siffran visar hur många som är nya.' },
  statistics: { label: 'Statistik', tip: 'Vad lagret är värt och vad ni har sålt för.' },
  import: { label: 'Importera från Excel', tip: 'Läs in artiklar från en Excelfil. Du får se vad som händer innan något sparas.' },
  mail: { label: 'Mejl', tip: 'Få ett mejl när en kund skickar en förfrågan.' },
  assistants: { label: 'Claude och ChatGPT', tip: 'Låt en AI-assistent söka i registret och föreslå svar till kunder.' },
  staff: { label: 'Personal', tip: 'Vilka som kan logga in. Här lägger du till en kollega.' },
  backup: { label: 'Backup', tip: WEB ? 'Hämta en kopia av hela registret som en fil.' : 'Spara en kopia av hela registret på ett USB-minne.' },
};
type Page = keyof typeof pages;
/** Used every day, so always in the menu. The rest is under Inställningar. */
const daily: Page[] = ['articles', 'locations', 'inquiries', 'statistics'];
const settings: Page[] = ['import', 'mail', 'assistants', 'staff', 'backup'];

export function App() {
  const [state, setState] = useState<ClientState>();
  const [changingServer, setChangingServer] = useState(false);
  const [updating, setUpdating] = useState(!WEB);
  const updated = useCallback(() => setUpdating(false), []);

  const refresh = useCallback(() => {
    void get<ClientState>('/client/state').then(setState);
  }, []);
  useEffect(refresh, [refresh]);
  useEffect(() => {
    const loggedOut = () => setState((s) => s && { ...s, logged_in: false });
    window.addEventListener(LOGGED_OUT, loggedOut);
    return () => window.removeEventListener(LOGGED_OUT, loggedOut);
  }, []);

  if (updating) return <UpdateAtStart onDone={updated} />;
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
  const page = first in pages || first === 'settings' ? (first as Page | 'settings') : 'articles';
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

  const logout = () => run(async () => {
    await post('/client/logout');
    onLoggedOut();
  });

  return (
    <div className="shell">
      <header className="top">
        <strong className="brand" title={version && `Version ${version}`}>Båtdelsbasen</strong>
        <nav aria-label="Huvudmeny">
          {daily.map((key) => (
            <TipButton key={key} tip={pages[key].tip} aria-current={page === key ? 'page' : undefined} onClick={() => go(key)}>
              {pages[key].label}{key === 'inquiries' && newInquiries > 0 && ` (${newInquiries})`}
            </TipButton>
          ))}
        </nav>
        <TipButton
          tip="Import från Excel, mejl, AI-assistenter, personal och backup."
          className="to-settings"
          aria-current={page === 'settings' ? 'page' : settings.includes(page) ? 'true' : undefined}
          onClick={() => go('settings')}
        >
          Inställningar
        </TipButton>
        <span className="me">{me?.name}</span>
        <TipButton
          tip="Loggar ut dig från den här datorn. Inget i registret ändras."
          className="logout"
          onClick={logout}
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
      {page === 'settings' && <Settings items={settings.map((key) => ({ page: key, ...pages[key] }))} name={me?.name} onLogout={logout} />}
      {page === 'import' && <Import />}
      {page === 'mail' && <Mail />}
      {page === 'assistants' && <Assistants />}
      {page === 'statistics' && <Statistics />}
      {page === 'staff' && <Staff />}
      {page === 'backup' && (WEB ? <WebBackup /> : <Backup />)}
    </div>
  );
}
