import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { DeploymentStatus } from '../core/models';

export const STATUS_LABEL: Record<DeploymentStatus, string> = {
  queued: 'En file',
  building: 'En cours',
  running: 'En ligne',
  failed: 'Échec',
  stopped: 'Arrêté',
};

/** Colored dot + label. Only "building" moves: it is the one live state. */
@Component({
  selector: 'dh-status',
  template: `<span class="dot" aria-hidden="true"></span><span class="label">{{ label() }}</span>`,
  host: { '[class]': '"st st-" + (status() ?? "none")', role: 'status' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    :host {
      --c: var(--text-3);
      display: inline-flex;
      align-items: center;
      gap: 7px;
      height: 22px;
      padding: 0 9px 0 8px;
      border-radius: var(--r-pill);
      background: color-mix(in oklch, var(--c) 12%, transparent);
      color: color-mix(in oklch, var(--c) 82%, var(--text));
      font: 500 12px/1 var(--font-ui);
      white-space: nowrap;
    }
    :host(.st-running) {
      --c: var(--st-running);
    }
    :host(.st-building) {
      --c: var(--st-building);
    }
    :host(.st-queued) {
      --c: var(--st-queued);
    }
    :host(.st-failed) {
      --c: var(--st-failed);
    }
    :host(.st-stopped) {
      --c: var(--st-stopped);
    }
    .dot {
      position: relative;
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--c);
    }
    :host(.st-building) .dot::after {
      content: '';
      position: absolute;
      inset: 0;
      border-radius: 50%;
      background: var(--c);
      animation: pulse 1.6s var(--ease-out) infinite;
    }
    @keyframes pulse {
      from {
        transform: scale(1);
        opacity: 0.7;
      }
      to {
        transform: scale(2.8);
        opacity: 0;
      }
    }
  `,
})
export class StatusBadge {
  readonly status = input<DeploymentStatus | null | undefined>();
  protected readonly label = computed(() => {
    const s = this.status();
    return s ? STATUS_LABEL[s] : 'Jamais déployé';
  });
}
