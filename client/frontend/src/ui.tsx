import { useId, useState, type FormEvent, type ReactNode } from 'react';
import { explain } from './api';
import { Help } from './Tip';

/** Without a mouse, focus on a field brings up a keyboard that hides half the page. */
export const hasMouse = matchMedia('(pointer: fine)').matches;

/** hint is always shown. help is a longer explanation behind a question mark. */
export function Field({ label, hint, help, children }: { label: string; hint?: string; help?: string; children: (id: string) => ReactNode }) {
  const id = useId();
  return (
    <div className="field">
      <div className="with-help">
        <label htmlFor={id}>{label}</label>
        {help && <Help about={label}>{help}</Help>}
      </div>
      {children(id)}
      {hint && <span className="hint">{hint}</span>}
    </div>
  );
}

export function TextField(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  hint?: string;
  help?: string;
  required?: boolean;
  autoFocus?: boolean;
  inputMode?: 'decimal' | 'numeric' | 'url' | 'email';
}) {
  return (
    <Field label={props.label} hint={props.hint} help={props.help}>
      {(id) => (
        <input
          id={id}
          value={props.value}
          required={props.required}
          autoFocus={props.autoFocus}
          inputMode={props.inputMode}
          autoComplete="off"
          onChange={(e) => props.onChange(e.target.value)}
        />
      )}
    </Field>
  );
}

/** Runs one action at a time and keeps what went wrong with the latest one. */
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await action();
    } catch (err) {
      setError(explain(err));
    } finally {
      setBusy(false);
    }
  }
  /** For onSubmit. */
  const submit = (action: () => Promise<void>) => (e: FormEvent) => {
    e.preventDefault();
    void run(action);
  };
  return { busy, error, setError, run, submit };
}

export function ErrorText({ children }: { children: string }) {
  return children ? <p className="error" role="alert">{children}</p> : null;
}
