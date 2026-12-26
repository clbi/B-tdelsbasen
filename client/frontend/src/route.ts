import { useSyncExternalStore } from 'react';

const subscribe = (changed: () => void) => {
  window.addEventListener('hashchange', changed);
  return () => window.removeEventListener('hashchange', changed);
};

/** The parts after # in the address, such as ['articles', '12']. The back button on a phone follows them. */
export function useRoute(): string[] {
  return useSyncExternalStore(subscribe, () => location.hash).slice(1).split('/');
}

export function go(route: string) {
  location.hash = route;
}

/** Goes there without leaving the current place for the back button to find. */
export function goInstead(route: string) {
  location.replace(`#${route}`);
}
