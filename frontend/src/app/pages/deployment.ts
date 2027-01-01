import { Icon } from '../shared/icon';
import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { MatButton } from '@angular/material/button';
import { MatSlideToggle } from '@angular/material/slide-toggle';
import { MatTooltip } from '@angular/material/tooltip';
import { RouterLink } from '@angular/router';
import { map, switchMap } from 'rxjs';
import { Api } from '../core/api';
import { AuthService } from '../core/auth';
import { Clock } from '../core/clock';
import { toUiError } from '../core/errors';
import { LogStream, StreamState } from '../core/log-stream';
import { Deployment } from '../core/models';
import { StateView } from '../shared/state-view';
import { StatusBadge } from '../shared/status-badge';
import { AgoPipe, DateTimePipe, DurationPipe, ShaPipe } from '../shared/time';

const STREAM_LABEL: Record<StreamState, string> = {
  connecting: 'Connexion…',
  live: 'En direct',
  reconnecting: 'Reconnexion…',
  closed: 'Terminé',
  error: 'Flux indisponible',
};

@Component({
  selector: 'dh-deployment',
  imports: [
    Icon,
    RouterLink,
    MatButton,
    MatSlideToggle,
    MatTooltip,
    StatusBadge,
    StateView,
    AgoPipe,
    DateTimePipe,
    DurationPipe,
    ShaPipe,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page">
      @if (data.error() && !data.hasValue()) {
        <nav class="crumbs" aria-label="Fil d'Ariane"><a routerLink="/">Projets</a></nav>
        <dh-state
          kind="error"
          [error]="error()"
          title="Impossible de charger le déploiement"
          (retry)="data.reload()"
        />
      } @else if (!data.hasValue()) {
        <nav class="crumbs" aria-label="Fil d'Ariane"><a routerLink="/">Projets</a></nav>
        <dh-state kind="loading" [rows]="6" />
      } @else {
        @let p = data.value()!.project;
        @let d = deployment()!;
        <nav class="crumbs" aria-label="Fil d'Ariane">
          <a routerLink="/">Projets</a><span aria-hidden="true">/</span>
          <a [routerLink]="['/projects', p.id]">{{ p.name }}</a>
        </nav>

        <header class="page-head">
          <div class="title">
            <h1>
              <span class="mono hash">#{{ d.id }}</span> <dh-status [status]="d.status" />
            </h1>
            <p class="muted sub">
              @if (d.rollback_of) {
                Restauration du déploiement
                <a class="mono" [routerLink]="['/deployments', d.rollback_of]"
                  >#{{ d.rollback_of }}</a
                >
                ·
              }
              créé {{ d.created_at | ago: clock.now() }}
            </p>
          </div>
          @if (d.status === 'running' && d.url) {
            <a
              matButton="filled"
              class="press"
              [href]="d.url"
              target="_blank"
              rel="noopener noreferrer"
            >
              Ouvrir l'application<dh-icon name="arrow_outward" class="trail" />
            </a>
          }
        </header>

        <dl class="facts">
          <div>
            <dt>Commit</dt>
            <dd class="mono">{{ (d.commit_sha | sha) || '-' }}</dd>
          </div>
          <div>
            <dt>Durée</dt>
            <dd class="num">{{ (d.created_at | duration: d.finished_at : clock.now()) || '-' }}</dd>
          </div>
          <div>
            <dt>Démarré</dt>
            <dd [matTooltip]="d.started_at | datetime">
              {{ d.started_at ? (d.started_at | ago: clock.now()) : '-' }}
            </dd>
          </div>
          <div class="wide">
            <dt>Image</dt>
            <dd class="mono">{{ d.image_tag || '-' }}</dd>
          </div>
          @if (d.url) {
            <div class="wide">
              <dt>URL</dt>
              <dd class="mono">
                <a [href]="d.url" target="_blank" rel="noopener noreferrer">{{ d.url }}</a>
              </dd>
            </div>
          }
        </dl>

        @if (d.status === 'failed' && d.error) {
          <p class="failure" role="alert">
            <dh-icon name="error" /><span class="mono">{{ d.error }}</span>
          </p>
        }

        <section class="console" aria-label="Logs du déploiement">
          <header class="bar">
            <span class="conn" [class]="'conn conn-' + stream().state()" aria-live="polite">
              <span class="dot" aria-hidden="true"></span>{{ streamLabel() }}
              @if (stream().state() === 'reconnecting' && stream().attempt() > 1) {
                <span class="faint">(essai {{ stream().attempt() }})</span>
              }
            </span>
            <span class="count num">{{ stream().lines().length }} lignes</span>
            <span class="spacer"></span>
            @if (stream().state() === 'error' || stream().state() === 'reconnecting') {
              <button matButton type="button" class="on-console" (click)="stream().retry()">
                Reconnecter
              </button>
            }
            <mat-slide-toggle
              [checked]="follow()"
              (change)="setFollow($event.checked)"
              class="follow"
              >Défilement auto</mat-slide-toggle
            >
          </header>
          <div
            class="scroller"
            #scroller
            (scroll)="onScroll()"
            tabindex="0"
            aria-label="Sortie du build"
            role="log"
          >
            @if (!stream().lines().length) {
              <p class="placeholder">
                @switch (stream().state()) {
                  @case ('error') {
                    Le flux de logs n'est pas joignable. Utilisez « Reconnecter ».
                  }
                  @case ('closed') {
                    Aucune ligne enregistrée pour ce déploiement.
                  }
                  @default {
                    En attente des premières lignes…
                  }
                }
              </p>
            } @else {
              <ol>
                @for (l of stream().lines(); track l.id) {
                  <li [class.sys]="l.stream === 'system'">
                    <span class="ln num" aria-hidden="true"></span
                    ><span class="tx">{{ l.line }}</span>
                  </li>
                }
              </ol>
            }
          </div>
          @if (!follow() && stream().lines().length) {
            <button type="button" class="jump" (click)="setFollow(true)">
              <dh-icon name="arrow_downward" />Dernières lignes
            </button>
          }
        </section>
      }
    </div>
  `,
  styles: `
    .crumbs {
      display: flex;
      gap: var(--s-2);
      margin-bottom: var(--s-2);
      font-size: 13px;
      color: var(--text-3);
      a {
        color: var(--text-2);
        text-decoration: none;
      }
      a:hover {
        color: var(--text);
        text-decoration: underline;
        text-underline-offset: 3px;
      }
    }
    h1 {
      display: flex;
      align-items: center;
      gap: var(--s-3);
      font-size: 26px;
    }
    .hash {
      font-size: 24px;
      font-weight: 600;
      letter-spacing: -0.02em;
    }
    .sub {
      margin: var(--s-1) 0 0;
      font-size: 13px;
      a {
        color: inherit;
      }
    }
    .trail {
      margin-left: 6px;
      font-size: 16px;
    }
    .facts {
      display: grid;
      grid-template-columns: repeat(3, minmax(0, 160px)) minmax(0, 1fr);
      gap: var(--s-4) var(--s-5);
      margin: 0 0 var(--s-5);
      padding: var(--s-4) 0;
      border-top: 1px solid var(--line);
      border-bottom: 1px solid var(--line);
      dt {
        font: 500 11px/1 var(--font-mono);
        letter-spacing: 0.06em;
        text-transform: uppercase;
        color: var(--text-3);
      }
      dd {
        margin: var(--s-2) 0 0;
        overflow-wrap: anywhere;
      }
      dd a {
        color: var(--text);
        text-underline-offset: 3px;
      }
      .wide:last-child:nth-child(5) {
        grid-column: 1 / -1;
      }
    }
    .failure {
      display: flex;
      gap: var(--s-2);
      align-items: flex-start;
      margin: 0 0 var(--s-4);
      padding: var(--s-3);
      border-radius: var(--r-sm);
      background: color-mix(in oklch, var(--st-failed) 10%, transparent);
      color: color-mix(in oklch, var(--st-failed) 80%, var(--text));
      overflow-wrap: anywhere;
    }
    .console {
      position: relative;
      border-radius: var(--r-md);
      background: var(--console);
      color: oklch(0.88 0.006 230);
      overflow: hidden;
      box-shadow: 0 0 0 1px var(--line);
    }
    .bar {
      display: flex;
      align-items: center;
      gap: var(--s-3);
      min-height: 48px;
      padding: var(--s-1) var(--s-3) var(--s-1) var(--s-4);
      border-bottom: 1px solid oklch(1 0 0 / 0.07);
      font-size: 13px;
    }
    .spacer {
      flex: 1;
    }
    .count {
      color: oklch(0.6 0.01 235);
      font-size: 12px;
    }
    .conn {
      --c: oklch(0.6 0.01 235);
      display: inline-flex;
      align-items: center;
      gap: 7px;
      font-weight: 500;
      .faint {
        color: oklch(0.6 0.01 235);
        font-weight: 400;
      }
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--c);
    }
    .conn-live {
      --c: oklch(0.78 0.15 155);
    }
    .conn-live .dot {
      animation: blink 2s ease-in-out infinite;
    }
    .conn-connecting,
    .conn-reconnecting {
      --c: oklch(0.83 0.14 80);
    }
    .conn-error {
      --c: oklch(0.71 0.17 25);
    }
    @keyframes blink {
      50% {
        opacity: 0.35;
      }
    }
    .on-console {
      --mat-button-text-label-text-color: oklch(0.88 0.006 230);
    }
    .follow {
      --mat-slide-toggle-label-text-color: oklch(0.8 0.006 230);
      --mat-slide-toggle-selected-track-color: oklch(0.95 0.004 230);
      --mat-slide-toggle-selected-hover-track-color: oklch(0.95 0.004 230);
      --mat-slide-toggle-selected-focus-track-color: oklch(0.95 0.004 230);
      --mat-slide-toggle-selected-pressed-track-color: oklch(0.95 0.004 230);
      --mat-slide-toggle-selected-handle-color: oklch(0.18 0.01 240);
      --mat-slide-toggle-selected-hover-handle-color: oklch(0.18 0.01 240);
      --mat-slide-toggle-selected-focus-handle-color: oklch(0.18 0.01 240);
      --mat-slide-toggle-selected-pressed-handle-color: oklch(0.18 0.01 240);
      --mat-slide-toggle-selected-icon-color: oklch(0.95 0.004 230);
      --mat-slide-toggle-unselected-track-color: oklch(1 0 0 / 0.1);
      --mat-slide-toggle-unselected-hover-track-color: oklch(1 0 0 / 0.14);
      --mat-slide-toggle-unselected-focus-track-color: oklch(1 0 0 / 0.14);
      --mat-slide-toggle-unselected-pressed-track-color: oklch(1 0 0 / 0.14);
      --mat-slide-toggle-track-outline-color: oklch(1 0 0 / 0.25);
      --mat-slide-toggle-unselected-handle-color: oklch(0.7 0.01 235);
      --mat-slide-toggle-unselected-hover-handle-color: oklch(0.8 0.01 235);
      --mat-slide-toggle-unselected-focus-handle-color: oklch(0.8 0.01 235);
      --mat-slide-toggle-unselected-pressed-handle-color: oklch(0.8 0.01 235);
    }
    .scroller {
      height: min(62vh, 640px);
      overflow: auto;
      overscroll-behavior: contain;
      padding: var(--s-3) 0;
      font: 400 12.5px/1.65 var(--font-mono);
      font-variant-ligatures: none;
      &:focus-visible {
        outline-offset: -2px;
      }
    }
    ol {
      list-style: none;
      margin: 0;
      padding: 0;
      counter-reset: ln;
    }
    li {
      display: grid;
      grid-template-columns: 56px minmax(0, 1fr);
      counter-increment: ln;
      padding-right: var(--s-4);
      &:hover {
        background: oklch(1 0 0 / 0.035);
      }
    }
    .ln::before {
      content: counter(ln);
      display: block;
      padding-right: var(--s-3);
      text-align: right;
      color: oklch(0.48 0.01 235);
      user-select: none;
    }
    .tx {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
    .tx {
      color: oklch(0.78 0.008 235);
    }
    .sys .tx {
      color: oklch(0.97 0.004 230);
    }
    .placeholder {
      margin: 0;
      padding: var(--s-4);
      color: oklch(0.6 0.01 235);
      font-family: var(--font-ui);
    }
    .jump {
      position: absolute;
      right: var(--s-4);
      bottom: var(--s-4);
      display: inline-flex;
      align-items: center;
      gap: 6px;
      height: 32px;
      padding: 0 var(--s-3) 0 10px;
      border: 0;
      border-radius: var(--r-pill);
      background: oklch(0.95 0.004 230);
      color: oklch(0.18 0.01 240);
      font: 500 13px/1 var(--font-ui);
      cursor: pointer;
      box-shadow: 0 6px 20px oklch(0 0 0 / 0.4);
      animation: rise 200ms var(--ease-out);
      .icon {
        font-size: 16px;
      }
    }
    @keyframes rise {
      from {
        opacity: 0;
        transform: translateY(6px);
      }
    }
    @media (max-width: 720px) {
      .facts {
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .facts .wide {
        grid-column: 1 / -1;
      }
      .count {
        display: none;
      }
      .bar {
        flex-wrap: wrap;
      }
      li {
        grid-template-columns: 40px minmax(0, 1fr);
      }
      .scroller {
        height: 60vh;
      }
    }
  `,
})
export class DeploymentPage {
  private readonly api = inject(Api);
  private readonly auth = inject(AuthService);
  protected readonly clock = inject(Clock);

  readonly id = input.required<string>();

  protected readonly data = rxResource({
    params: () => Number(this.id()),
    stream: ({ params }) =>
      this.api
        .getDeployment(params)
        .pipe(
          switchMap((deployment) =>
            this.api
              .getProject(deployment.project_id)
              .pipe(map((project) => ({ deployment, project }))),
          ),
        ),
  });
  protected readonly error = computed(() =>
    this.data.error() ? toUiError(this.data.error()) : null,
  );

  /** One log stream per deployment id; replaced when the route changes. */
  protected readonly stream = computed(
    () => new LogStream(Number(this.id()), { token: () => this.auth.token() }),
  );
  /** Live status from the socket wins over the REST snapshot. */
  protected readonly deployment = computed<Deployment | null>(
    () =>
      this.stream().deployment() ?? (this.data.hasValue() ? this.data.value()!.deployment : null),
  );
  protected readonly streamLabel = computed(() => STREAM_LABEL[this.stream().state()]);
  protected readonly follow = signal(true);

  private readonly scroller = viewChild<ElementRef<HTMLElement>>('scroller');

  constructor() {
    effect((onCleanup) => {
      const s = this.stream();
      untracked(() => s.connect());
      onCleanup(() => s.dispose());
    });
    // Keep the newest line in view while following.
    afterRenderEffect(() => {
      this.stream().lines();
      const el = this.scroller()?.nativeElement;
      if (el && this.follow()) el.scrollTop = el.scrollHeight;
    });
  }

  protected setFollow(on: boolean): void {
    this.follow.set(on);
    const el = this.scroller()?.nativeElement;
    if (on && el) el.scrollTop = el.scrollHeight;
  }

  /** Scrolling up pauses following; reaching the bottom resumes it. */
  protected onScroll(): void {
    const el = this.scroller()?.nativeElement;
    if (!el) return;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
    if (atBottom !== this.follow()) this.follow.set(atBottom);
  }
}
