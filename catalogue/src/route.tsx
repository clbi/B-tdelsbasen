import { useSyncExternalStore, type AnchorHTMLAttributes, type MouseEvent } from 'react';

const base = import.meta.env.BASE_URL;
const MOVED = 'moved';

const subscribe = (changed: () => void) => {
  window.addEventListener('popstate', changed);
  window.addEventListener(MOVED, changed);
  return () => {
    window.removeEventListener('popstate', changed);
    window.removeEventListener(MOVED, changed);
  };
};

export type Route = { article?: number; query: string };

/** /delar/12 is an article and /delar/?q=impeller a search. */
export function useRoute(): Route {
  const url = new URL(useSyncExternalStore(subscribe, () => location.href));
  return { article: Number(url.pathname.slice(base.length)) || undefined, query: url.searchParams.get('q') ?? '' };
}

export const listPath = (query: string) => base + (query && `?${new URLSearchParams({ q: query })}`);
export const articlePath = (id: number) => `${base}${id}`;

/** Remembers a search in the address, so that the back button returns to it. */
export function rememberQuery(query: string) {
  history.replaceState(null, '', listPath(query));
  window.dispatchEvent(new Event(MOVED));
}

/** A link that changes page without loading everything again. */
export function Link({ href, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
  const follow = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    history.pushState(null, '', href);
    window.dispatchEvent(new Event(MOVED));
    window.scrollTo(0, 0);
  };
  return <a {...rest} href={href} onClick={follow} />;
}
