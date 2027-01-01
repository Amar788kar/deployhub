import { Icon } from './icon';
import { IconName } from './icons.generated';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButton } from '@angular/material/button';
import { UiError } from '../core/errors';

/**
 * The three non-happy states every page needs. Loading shows skeleton rows
 * shaped like the content, so the layout does not jump when data arrives.
 */
@Component({
  selector: 'dh-state',
  imports: [Icon, MatButton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @switch (kind()) {
      @case ('loading') {
        <div class="skeleton" aria-busy="true" aria-label="Chargement">
          @for (r of rowsArray(); track $index) {
            <div class="row" [style.--w]="widths[$index % widths.length]"></div>
          }
        </div>
      }
      @case ('error') {
        <div class="box error" role="alert">
          <dh-icon name="error" />
          <div>
            <p class="title">{{ title() || 'Chargement impossible' }}</p>
            <p class="muted">{{ error()?.message }}</p>
          </div>
          <button matButton="outlined" type="button" (click)="retry.emit()">Réessayer</button>
        </div>
      }
      @case ('empty') {
        <div class="box empty">
          <dh-icon [name]="icon()" class="glyph" />
          <p class="title">{{ title() }}</p>
          <p class="muted">{{ message() }}</p>
          <ng-content />
        </div>
      }
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .skeleton {
      padding-top: var(--s-2);
    }
    .row {
      height: 44px;
      border-top: 1px solid var(--line);
      position: relative;
    }
    .row::before {
      content: '';
      position: absolute;
      left: 0;
      top: 16px;
      height: 12px;
      width: var(--w, 60%);
      border-radius: var(--r-xs);
      background: var(--surface-3);
      animation: breathe 1.4s ease-in-out infinite;
    }
    @keyframes breathe {
      50% {
        opacity: 0.45;
      }
    }
    .box {
      display: flex;
      gap: var(--s-3);
      padding: var(--s-5);
    }
    .error {
      align-items: center;
      margin-top: var(--s-3);
      border-radius: var(--r-md);
      background: color-mix(in oklch, var(--st-failed) 9%, transparent);
      .icon {
        color: var(--st-failed);
        font-size: 22px;
      }
      div {
        flex: 1;
      }
      p {
        margin: 0;
      }
    }
    .empty {
      flex-direction: column;
      align-items: flex-start;
      padding: var(--s-7) 0;
      max-width: 52ch;
      p {
        margin: 0;
      }
    }
    .glyph {
      font-size: 28px;
      color: var(--text-3);
      margin-bottom: var(--s-2);
    }
    .title {
      font-weight: 600;
    }
  `,
})
export class StateView {
  readonly kind = input.required<'loading' | 'error' | 'empty'>();
  readonly error = input<UiError | null>(null);
  readonly title = input('');
  readonly message = input('');
  readonly icon = input<IconName>('inbox');
  readonly rows = input(4);
  readonly retry = output<void>();

  protected readonly widths = ['62%', '48%', '71%', '39%', '56%'];
  protected rowsArray(): number[] {
    return Array.from({ length: this.rows() });
  }
}
