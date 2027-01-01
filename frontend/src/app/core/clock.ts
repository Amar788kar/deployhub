import { DestroyRef, inject, Injectable, signal } from '@angular/core';

/** A shared "now" for relative times and running durations. */
@Injectable({ providedIn: 'root' })
export class Clock {
  readonly now = signal(Date.now());

  constructor() {
    const id = setInterval(() => this.now.set(Date.now()), 1000);
    inject(DestroyRef).onDestroy(() => clearInterval(id));
  }
}

/**
 * Calls fn every `ms` while the tab is visible, and once when it becomes
 * visible again. Returns a stop function. Used to refresh lists while a
 * deployment is in progress.
 */
export function pollWhileVisible(fn: () => void, ms: () => number): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const tick = () => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (document.visibilityState === 'visible') fn();
      tick();
    }, ms());
  };
  const onVisible = () => document.visibilityState === 'visible' && fn();
  document.addEventListener('visibilitychange', onVisible);
  tick();
  return () => {
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', onVisible);
  };
}
