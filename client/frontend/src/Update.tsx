import { useEffect, useState } from 'react';
import { get, post, type UpdateStatus } from './api';
import { ErrorText, useAction } from './ui';

const LONGEST_CHECK = 5000;

const steps = {
  checking: 'Letar efter en ny version av programmet.',
  downloading: 'Hämtar en ny version av programmet.',
  installing: 'Installerar den nya versionen. Programmet öppnas igen av sig självt.',
};

/**
 * Shown when the program starts, until it is known to be the latest version. Restarts into a new one.
 * Calls onDone when the person can start working. A download then goes on, and UpdateNotice tells when it is ready.
 */
export function UpdateAtStart({ onDone }: { onDone: () => void }) {
  const [step, setStep] = useState<keyof typeof steps>();
  useEffect(() => {
    const started = Date.now();
    let stopped = false;
    let timer: number | undefined;
    const look = async () => {
      const status = await get<UpdateStatus>('/client/update').catch(() => undefined);
      if (stopped) return;
      if (status?.ready) {
        setStep('installing');
        // The window closes, unless the new version can't be started.
        await post('/client/update').catch(onDone);
        return;
      }
      if (!status?.starting || (status.starting === 'checking' && Date.now() - started > LONGEST_CHECK)) return onDone();
      setStep(status.starting);
      timer = window.setTimeout(look, 200);
    };
    void look();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [onDone]);

  return (
    <main className="start">
      {step && (
        <div>
          <h1>Båtdelsbasen</h1>
          <p role="status">{steps[step]}</p>
          {step === 'downloading' && <button type="button" className="button quiet" onClick={onDone}>Fortsätt utan att vänta</button>}
        </div>
      )}
    </main>
  );
}

/** Tells that a new version was downloaded while the program was in use. It is installed when the program closes, so nobody has to do anything. */
export function UpdateNotice() {
  const [ready, setReady] = useState('');
  const { busy, error, run } = useAction();
  useEffect(() => {
    const load = () => void get<UpdateStatus>('/client/update').then((status) => setReady(status.ready), () => {});
    load();
    const timer = window.setInterval(load, 10_000);
    return () => window.clearInterval(timer);
  }, []);

  if (!ready) return null;
  return (
    <div className="update-notice" role="status">
      <span>En ny version av programmet är hämtad. Den installeras nästa gång du stänger programmet.</span>
      <button type="button" className="link" disabled={busy} onClick={() => run(() => post('/client/update'))}>
        {busy ? 'Startar om…' : 'Starta om nu'}
      </button>
      <ErrorText>{error}</ErrorText>
    </div>
  );
}
