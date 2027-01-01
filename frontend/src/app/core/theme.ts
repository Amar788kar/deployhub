import { DOCUMENT } from '@angular/common';
import { effect, inject, Injectable, signal } from '@angular/core';

export type ThemeChoice = 'dark' | 'light' | 'system';

const KEY = 'deployhub.theme';
const ORDER: ThemeChoice[] = ['dark', 'light', 'system'];

/** Dark by default (operator tool). The choice is stored per browser. */
@Injectable({ providedIn: 'root' })
export class ThemeService {
  private readonly doc = inject(DOCUMENT);
  readonly choice = signal<ThemeChoice>(this.read());

  constructor() {
    effect(() => {
      const c = this.choice();
      this.doc.documentElement.dataset['theme'] = c;
      try {
        localStorage.setItem(KEY, c);
      } catch {
        /* storage disabled */
      }
    });
  }

  cycle(): void {
    this.choice.update((c) => ORDER[(ORDER.indexOf(c) + 1) % ORDER.length]);
  }

  private read(): ThemeChoice {
    try {
      const v = localStorage.getItem(KEY);
      return ORDER.includes(v as ThemeChoice) ? (v as ThemeChoice) : 'dark';
    } catch {
      return 'dark';
    }
  }
}
