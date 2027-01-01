import { Icon } from './shared/icon';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { MatIconButton } from '@angular/material/button';
import { MatTooltip } from '@angular/material/tooltip';
import { RouterLink, RouterOutlet } from '@angular/router';
import { AuthService } from './core/auth';
import { ThemeChoice, ThemeService } from './core/theme';
import { IconName } from './shared/icons.generated';

const THEME_ICON: Record<ThemeChoice, IconName> = {
  dark: 'dark_mode',
  light: 'light_mode',
  system: 'contrast',
};

/** Top bar + content column for every signed-in page. */
@Component({
  selector: 'dh-shell',
  imports: [Icon, RouterOutlet, RouterLink, MatIconButton, MatTooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <a class="skip-link" href="#main">Aller au contenu</a>
    <header class="bar">
      <a routerLink="/" class="brand" aria-label="DeployHub, accueil">
        <span class="mark" aria-hidden="true"><span></span></span>
        <span class="word">deployhub</span>
      </a>
      <span class="env mono" title="Instance auto-hébergée">self-hosted</span>
      <span class="spacer"></span>
      <button
        matIconButton
        type="button"
        (click)="theme.cycle()"
        [matTooltip]="themeLabel()"
        [attr.aria-label]="themeLabel()"
      >
        <dh-icon [name]="themeIcon()" />
      </button>
      <button
        matIconButton
        type="button"
        (click)="auth.logout()"
        matTooltip="Se déconnecter"
        aria-label="Se déconnecter"
      >
        <dh-icon name="logout" />
      </button>
    </header>
    <main id="main" tabindex="-1">
      <router-outlet />
    </main>
  `,
  styles: `
    :host {
      display: block;
      min-height: 100%;
    }
    .bar {
      position: sticky;
      top: 0;
      z-index: 5;
      display: flex;
      align-items: center;
      gap: var(--s-3);
      height: 56px;
      padding: 0 var(--s-4) 0 var(--s-5);
      background: color-mix(in oklch, var(--canvas) 92%, transparent);
      border-bottom: 1px solid var(--line);
    }
    .brand {
      display: inline-flex;
      align-items: center;
      gap: 10px;
      text-decoration: none;
      border-radius: var(--r-sm);
    }
    .mark {
      display: grid;
      place-items: center;
      width: 22px;
      height: 22px;
      border-radius: var(--r-xs);
      border: 1px solid var(--line-strong);
      span {
        width: 8px;
        height: 8px;
        border-radius: 2px;
        background: var(--accent);
      }
    }
    .word {
      font: 600 15px/1 var(--font-mono);
      letter-spacing: -0.02em;
    }
    .env {
      padding: 3px 7px;
      border-radius: var(--r-xs);
      background: var(--surface-2);
      color: var(--text-3);
      font-size: 11px;
    }
    .spacer {
      flex: 1;
    }
    main {
      outline: none;
    }
    @media (max-width: 520px) {
      .bar {
        padding-left: var(--s-4);
      }
      .env {
        display: none;
      }
    }
  `,
})
export class Shell {
  protected readonly auth = inject(AuthService);
  protected readonly theme = inject(ThemeService);

  protected readonly themeIcon = computed(() => THEME_ICON[this.theme.choice()]);
  protected readonly themeLabel = computed(
    () =>
      ({
        dark: 'Thème sombre (cliquer pour clair)',
        light: 'Thème clair (cliquer pour système)',
        system: 'Thème du système (cliquer pour sombre)',
      })[this.theme.choice()],
  );
}
