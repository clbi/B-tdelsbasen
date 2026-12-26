import { useEffect, useState } from 'react';
import { get, post, type UpdateStatus } from './api';
import { ErrorText, useAction } from './ui';

/** Tells that a new version is downloaded. It is installed when the program closes, so nobody has to do anything. */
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
