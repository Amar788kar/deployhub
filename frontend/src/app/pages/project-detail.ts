import { Icon } from '../shared/icon';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  input,
  signal,
} from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { MatButton, MatIconButton } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatMenuModule } from '@angular/material/menu';
import { MatProgressSpinner } from '@angular/material/progress-spinner';
import { MatSnackBar } from '@angular/material/snack-bar';
import { MatTooltip } from '@angular/material/tooltip';
import { Router, RouterLink } from '@angular/router';
import { filter, forkJoin, switchMap } from 'rxjs';
import { Api } from '../core/api';
import { Clock, pollWhileVisible } from '../core/clock';
import { toUiError } from '../core/errors';
import { ACTIVE_STATUSES, Deployment } from '../core/models';
import { confirm } from '../shared/confirm-dialog';
import { StateView } from '../shared/state-view';
import { StatusBadge } from '../shared/status-badge';
import { AgoPipe, DateTimePipe, DurationPipe, RepoPipe, ShaPipe } from '../shared/time';

@Component({
  selector: 'dh-project-detail',
  imports: [
    Icon,
    RouterLink,
    MatButton,
    MatIconButton,
    MatMenuModule,
    MatProgressSpinner,
    MatTooltip,
    StatusBadge,
    StateView,
    AgoPipe,
    DateTimePipe,
    DurationPipe,
    RepoPipe,
    ShaPipe,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page">
      <nav class="crumbs" aria-label="Fil d'Ariane"><a routerLink="/">Projets</a></nav>

      @if (data.error() && !data.hasValue()) {
        <dh-state
          kind="error"
          [error]="error()"
          title="Impossible de charger le projet"
          (retry)="data.reload()"
        />
      } @else if (!data.hasValue()) {
        <div class="head-skeleton" aria-hidden="true"></div>
        <dh-state kind="loading" [rows]="5" />
      } @else {
        @let p = data.value()!.project;
        <header class="page-head">
          <div class="title">
            <h1>{{ p.name }}</h1>
            <p class="meta">
              <a class="mono repo" [href]="p.repo_url" target="_blank" rel="noopener noreferrer">
                <dh-icon name="commit" />{{ p.repo_url | repo }}
              </a>
              <span class="mono faint">branche {{ p.branch }}</span>
              <span class="mono faint">port {{ p.container_port }}</span>
            </p>
          </div>
          <div class="actions">
            <a matButton="outlined" [routerLink]="['/projects', p.id, 'edit']">Modifier</a>
            <button
              matButton="filled"
              type="button"
              class="press deploy"
              (click)="deploy()"
              [disabled]="deploying() || !!active()"
              [matTooltip]="active() ? 'Un déploiement est déjà en cours' : ''"
            >
              @if (deploying()) {
                <mat-progress-spinner
                  mode="indeterminate"
                  diameter="16"
                  strokeWidth="2"
                  aria-label="Déploiement"
                />
              } @else {
                <dh-icon name="rocket_launch" />
              }
              Déployer
            </button>
            <button
              matIconButton
              type="button"
              [matMenuTriggerFor]="more"
              aria-label="Plus d'actions"
            >
              <dh-icon name="more_vert" />
            </button>
            <mat-menu #more="matMenu" xPosition="before">
              <button mat-menu-item type="button" class="danger-item" (click)="remove()">
                <dh-icon name="delete" />Supprimer le projet
              </button>
            </mat-menu>
          </div>
        </header>

        <section class="live" aria-label="Déploiement en ligne">
          <div>
            <p class="eyebrow">En ligne</p>
            @if (live(); as d) {
              <p class="live-line">
                <dh-status status="running" />
                @if (d.url) {
                  <a class="mono url" [href]="d.url" target="_blank" rel="noopener noreferrer">
                    {{ d.url }}<dh-icon name="arrow_outward" />
                  </a>
                }
              </p>
              <p class="faint small">
                Déploiement <a [routerLink]="['/deployments', d.id]" class="mono">#{{ d.id }}</a>
                @if (d.commit_sha) {
                  · commit <span class="mono">{{ d.commit_sha | sha }}</span>
                }
                · démarré {{ d.started_at | ago: clock.now() }}
              </p>
            } @else {
              <p class="live-line">
                <dh-status [status]="null" /><span class="muted">Aucune version ne tourne.</span>
              </p>
            }
          </div>
          @if (active(); as d) {
            <a class="inflight" [routerLink]="['/deployments', d.id]">
              <dh-status [status]="d.status" />
              <span
                >Déploiement <span class="mono">#{{ d.id }}</span> en cours,
                {{ d.created_at | duration: null : clock.now() }}</span
              >
              <dh-icon name="chevron_right" />
            </a>
          }
        </section>

        <section class="section" aria-labelledby="history-title">
          <header>
            <h2 id="history-title">Historique</h2>
            <span class="faint small num"
              >{{ history().length }} déploiement{{ history().length > 1 ? 's' : '' }}</span
            >
          </header>
          @if (!history().length) {
            <dh-state
              kind="empty"
              icon="history"
              title="Pas encore de déploiement"
              message="Lancez le premier : DeployHub clone la branche, construit l'image, démarre le conteneur et vérifie qu'il répond."
            />
          } @else {
            <table class="table history">
              <thead>
                <tr>
                  <th scope="col">#</th>
                  <th scope="col">Statut</th>
                  <th scope="col">Commit</th>
                  <th scope="col">Créé</th>
                  <th scope="col" class="r">Durée</th>
                  <th scope="col"><span class="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody>
                @for (d of history(); track d.id) {
                  <tr>
                    <td class="mono">
                      <a [routerLink]="['/deployments', d.id]">#{{ d.id }}</a>
                    </td>
                    <td>
                      <dh-status [status]="d.status" />
                      @if (d.rollback_of) {
                        <span
                          class="tag mono"
                          matTooltip="Retour à l'image du déploiement #{{ d.rollback_of }}"
                        >
                          <dh-icon name="undo" />#{{ d.rollback_of }}
                        </span>
                      }
                    </td>
                    <td class="mono">
                      @if (d.commit_sha) {
                        {{ d.commit_sha | sha }}
                      } @else {
                        <span class="faint">-</span>
                      }
                    </td>
                    <td class="muted" [matTooltip]="d.created_at | datetime">
                      {{ d.created_at | ago: clock.now() }}
                    </td>
                    <td class="r num muted">
                      {{ d.created_at | duration: d.finished_at : clock.now() }}
                    </td>
                    <td class="row-actions">
                      @if (canRollback(d)) {
                        <button
                          matButton
                          type="button"
                          (click)="rollback(d)"
                          [disabled]="!!active() || deploying()"
                        >
                          <dh-icon name="undo" />Restaurer
                        </button>
                      }
                      <a matButton [routerLink]="['/deployments', d.id]">Logs</a>
                    </td>
                  </tr>
                  @if (d.status === 'failed' && d.error) {
                    <tr class="err-row">
                      <td></td>
                      <td colspan="5">
                        <span class="mono err">{{ d.error }}</span>
                      </td>
                    </tr>
                  }
                }
              </tbody>
            </table>
          }
        </section>
      }
    </div>
  `,
  styles: `
    .crumbs {
      margin-bottom: var(--s-2);
      font-size: 13px;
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
    .head-skeleton {
      height: 64px;
      margin-bottom: var(--s-5);
      border-radius: var(--r-sm);
      background: var(--surface-2);
      width: 40%;
    }
    .title h1 {
      font-size: 26px;
      letter-spacing: -0.012em;
    }
    .meta {
      display: flex;
      flex-wrap: wrap;
      gap: var(--s-2) var(--s-4);
      margin: var(--s-2) 0 0;
      font-size: 13px;
    }
    .repo {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      color: var(--text-2);
      text-decoration: none;
      .icon {
        font-size: 16px;
      }
      &:hover {
        color: var(--text);
        text-decoration: underline;
        text-underline-offset: 3px;
      }
    }
    .actions {
      display: flex;
      gap: var(--s-2);
      align-items: center;
      .deploy {
        min-width: 132px;
      }
      .deploy .icon {
        margin-right: 6px;
        font-size: 18px;
      }
      mat-progress-spinner {
        margin-right: var(--s-2);
        --mat-progress-spinner-active-indicator-color: currentColor;
      }
    }
    .danger-item {
      color: var(--st-failed);
      .icon {
        margin-right: var(--s-3);
      }
    }
    .live {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: var(--s-4);
      padding: var(--s-4) var(--s-5);
      border-radius: var(--r-md);
      background: var(--surface-2);
      p {
        margin: 0;
      }
    }
    .live-line {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--s-3);
      margin-top: var(--s-2) !important;
    }
    .url {
      display: inline-flex;
      align-items: center;
      gap: 2px;
      font-size: 14px;
      color: var(--text);
      text-decoration: underline;
      text-decoration-color: var(--line-strong);
      text-underline-offset: 3px;
      overflow-wrap: anywhere;
      .icon {
        font-size: 15px;
        color: var(--text-3);
      }
      &:hover {
        text-decoration-color: currentColor;
      }
    }
    .small {
      font-size: 13px;
      margin-top: var(--s-2) !important;
    }
    .small a {
      color: inherit;
    }
    .inflight {
      display: inline-flex;
      align-items: center;
      gap: var(--s-3);
      padding: var(--s-2) var(--s-2) var(--s-2) var(--s-3);
      border-radius: var(--r-sm);
      background: var(--surface-1);
      box-shadow: 0 0 0 1px var(--line);
      text-decoration: none;
      font-size: 13px;
      .icon {
        color: var(--text-3);
      }
    }
    .history {
      margin-top: var(--s-2);
    }
    .history td a {
      text-decoration: none;
    }
    .history td a:hover {
      text-decoration: underline;
      text-underline-offset: 3px;
    }
    .r {
      text-align: right !important;
    }
    .tag {
      display: inline-flex;
      align-items: center;
      gap: 2px;
      margin-left: var(--s-2);
      font-size: 12px;
      color: var(--text-3);
      .icon {
        font-size: 14px;
      }
    }
    .row-actions {
      white-space: nowrap;
    }
    .row-actions .icon {
      font-size: 16px;
      margin-right: 4px;
    }
    .err-row td {
      border-top: 0;
      padding-top: 0;
      text-align: left !important;
    }
    .err {
      color: color-mix(in oklch, var(--st-failed) 80%, var(--text));
      font-size: 12px;
      overflow-wrap: anywhere;
    }
    @media (max-width: 720px) {
      .actions {
        width: 100%;
      }
      .history thead {
        display: none;
      }
      .history tr:not(.err-row) {
        display: grid;
        grid-template-columns: auto 1fr auto;
        gap: var(--s-1) var(--s-3);
        align-items: center;
        padding: var(--s-3) 0;
        border-top: 1px solid var(--line);
      }
      .history td {
        padding: 0;
        border: 0;
      }
      .history td:nth-child(3),
      .history td:nth-child(5) {
        display: none;
      }
      .history td:nth-child(4) {
        grid-column: 3;
        grid-row: 1;
      }
      .history td.row-actions {
        grid-column: 1 / -1;
        text-align: left;
        margin-left: -12px;
      }
      .err-row {
        display: block;
        padding-bottom: var(--s-3);
      }
      .err-row td:first-child {
        display: none;
      }
      .err-row td {
        display: block;
      }
    }
  `,
})
export class ProjectDetailPage {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly dialog = inject(MatDialog);
  private readonly snack = inject(MatSnackBar);
  protected readonly clock = inject(Clock);

  readonly id = input.required<string>();

  protected readonly data = rxResource({
    params: () => Number(this.id()),
    stream: ({ params }) =>
      forkJoin({
        project: this.api.getProject(params),
        deployments: this.api.listDeployments(params, 50),
      }),
  });
  protected readonly error = computed(() =>
    this.data.error() ? toUiError(this.data.error()) : null,
  );
  protected readonly history = computed<Deployment[]>(() =>
    this.data.hasValue() ? this.data.value()!.deployments : [],
  );
  protected readonly live = computed(
    () => this.history().find((d) => d.status === 'running') ?? null,
  );
  protected readonly active = computed(
    () => this.history().find((d) => ACTIVE_STATUSES.includes(d.status)) ?? null,
  );
  protected readonly deploying = signal(false);

  constructor() {
    const stop = pollWhileVisible(
      () => this.data.reload(),
      () => (this.active() ? 2500 : 15000),
    );
    inject(DestroyRef).onDestroy(stop);
  }

  /** Mirrors Engine.Rollback: a stopped deployment that ran and kept its image. */
  protected canRollback(d: Deployment): boolean {
    return d.status === 'stopped' && !!d.image_tag && !!d.started_at;
  }

  protected deploy(): void {
    const p = this.data.value()?.project;
    if (!p) return;
    this.deploying.set(true);
    this.api.deploy(p.id).subscribe({
      next: (d) => void this.router.navigate(['/deployments', d.id]),
      error: (err: unknown) => {
        this.deploying.set(false);
        this.snack.open(toUiError(err).message, 'Fermer');
        this.data.reload();
      },
    });
  }

  protected rollback(target: Deployment): void {
    confirm(this.dialog, {
      title: `Restaurer le déploiement #${target.id} ?`,
      body: "L'image de ce déploiement sera relancée sans reconstruction. La version en ligne sera arrêtée une fois la nouvelle en bonne santé.",
      detail: target.image_tag ?? undefined,
      confirm: 'Restaurer',
    })
      .pipe(
        filter(Boolean),
        switchMap(() => {
          this.deploying.set(true);
          return this.api.rollback(target.id);
        }),
      )
      .subscribe({
        next: (d) => void this.router.navigate(['/deployments', d.id]),
        error: (err: unknown) => {
          this.deploying.set(false);
          this.snack.open(toUiError(err).message, 'Fermer');
          this.data.reload();
        },
      });
  }

  protected remove(): void {
    const p = this.data.value()?.project;
    if (!p) return;
    confirm(this.dialog, {
      title: `Supprimer ${p.name} ?`,
      body: "Le conteneur en ligne est arrêté et supprimé, avec tout l'historique et les logs. Cette action est définitive.",
      confirm: 'Supprimer',
      danger: true,
    })
      .pipe(
        filter(Boolean),
        switchMap(() => this.api.deleteProject(p.id)),
      )
      .subscribe({
        next: () => {
          this.snack.open(`Projet ${p.name} supprimé`, undefined);
          void this.router.navigate(['/']);
        },
        error: (err: unknown) => this.snack.open(toUiError(err).message, 'Fermer'),
      });
  }
}
