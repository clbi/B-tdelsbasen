import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';

const MARGIN = 8;
const SHOW_DELAY = 400;
/** Long enough to move the pointer from the button to the text. */
const HIDE_DELAY = 150;

/** Opens at once or after a delay, and closes on Escape or a press anywhere else. */
function useTip() {
  const anchor = useRef<HTMLButtonElement>(null);
  const bubble = useRef<HTMLSpanElement>(null);
  const timer = useRef<number>(undefined);
  const [open, setOpen] = useState(false);
  const id = useId();

  const set = useCallback((next: boolean, delay = 0) => {
    window.clearTimeout(timer.current);
    if (delay) timer.current = window.setTimeout(() => setOpen(next), delay);
    else setOpen(next);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  useEffect(() => {
    if (!open) return;
    const press = (e: PointerEvent) => {
      const target = e.target as Node;
      if (!anchor.current?.contains(target) && !bubble.current?.contains(target)) set(false);
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') set(false);
    };
    document.addEventListener('pointerdown', press);
    document.addEventListener('keydown', key);
    return () => {
      document.removeEventListener('pointerdown', press);
      document.removeEventListener('keydown', key);
    };
  }, [open, set]);

  return { anchor, bubble, id, open, set };
}

/** The text itself. Lies outside the page's own boxes, so that a scrolling panel cannot cut it off. */
function Bubble(props: {
  id: string;
  anchor: RefObject<HTMLButtonElement | null>;
  bubble: RefObject<HTMLSpanElement | null>;
  /** Left out, the pointer goes through the text to what it covers. */
  onEnter?: () => void;
  onLeave?: () => void;
  children: ReactNode;
}) {
  const { anchor, bubble } = props;
  useLayoutEffect(() => {
    const place = () => {
      const el = bubble.current;
      const at = anchor.current?.getBoundingClientRect();
      if (!el || !at) return;
      const left = at.left + at.width / 2 - el.offsetWidth / 2;
      const above = at.top - el.offsetHeight - MARGIN;
      el.style.left = `${Math.max(MARGIN, Math.min(left, document.documentElement.clientWidth - el.offsetWidth - MARGIN))}px`;
      el.style.top = `${above >= MARGIN ? above : at.bottom + MARGIN}px`;
    };
    place();
    window.addEventListener('scroll', place, true);
    window.addEventListener('resize', place);
    return () => {
      window.removeEventListener('scroll', place, true);
      window.removeEventListener('resize', place);
    };
  }, [anchor, bubble]);

  return createPortal(
    <span ref={bubble} id={props.id} role="tooltip" className={props.onEnter ? 'tip' : 'tip passive'} onPointerEnter={props.onEnter} onPointerLeave={props.onLeave}>
      {props.children}
    </span>,
    document.body,
  );
}

/** A question mark that explains the thing beside it. Opens on hover, and stays open after a click, a tap or Enter. */
export function Help({ about, children }: { about: string; children: ReactNode }) {
  const { anchor, bubble, id, open, set } = useTip();
  const pinned = useRef(false);
  if (!open) pinned.current = false;

  const leave = () => {
    if (!pinned.current) set(false, HIDE_DELAY);
  };
  return (
    <>
      <button
        ref={anchor}
        type="button"
        className="help"
        aria-label={`Förklaring: ${about}`}
        aria-expanded={open}
        aria-describedby={open ? id : undefined}
        onPointerEnter={(e) => e.pointerType === 'mouse' && set(true)}
        onPointerLeave={(e) => e.pointerType === 'mouse' && leave()}
        onBlur={() => set(false)}
        onClick={() => {
          const next = !pinned.current;
          pinned.current = next;
          set(next);
        }}
      >
        ?
      </button>
      {open && <Bubble id={id} anchor={anchor} bubble={bubble} onEnter={() => set(true)} onLeave={leave}>{children}</Bubble>}
    </>
  );
}

/**
 * A button that says what it does on hover and keyboard focus. A touch screen never shows the tip,
 * so the page must also say anything a person needs to know.
 */
export function TipButton({ tip, onClick, ...button }: ButtonHTMLAttributes<HTMLButtonElement> & { tip: string }) {
  const { anchor, bubble, id, open, set } = useTip();
  return (
    <>
      <button
        type="button"
        {...button}
        ref={anchor}
        aria-describedby={open ? id : undefined}
        onPointerEnter={(e) => e.pointerType === 'mouse' && set(true, SHOW_DELAY)}
        onPointerLeave={() => set(false)}
        onFocus={(e) => e.currentTarget.matches(':focus-visible') && set(true)}
        onBlur={() => set(false)}
        onClick={(e) => {
          set(false);
          onClick?.(e);
        }}
      />
      {open && <Bubble id={id} anchor={anchor} bubble={bubble}>{tip}</Bubble>}
    </>
  );
}
