import { Icon } from '../shared/icon';
import { ChangeDetectionStrategy, Component, computed, DestroyRef, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { MatButton } from '@angular/material/button';
import { MatTooltip } from '@angular/material/tooltip';
import { Router, RouterLink } from '@angular/router';
import { Api } from '../core/api';
import { Clock, pollWhileVisible } from '../core/clock';
import { toUiError } from '../core/errors';
import { ACTIVE_STATUSES, DeploymentStatus, ProjectOverview } from '../core/models';
import { StateView } from '../shared/state-view';
import { StatusBadge } from '../shared/status-badge';
import { AgoPipe, DateTimePipe, RepoPipe, ShaPipe } from '../shared/time';

@Component({
  selector: 'dh-dashboard',
  imports: [
    Icon,
    RouterLink,
    MatButton,
    MatTooltip,
    StatusBadge,
    StateView,
    AgoPipe,
    DateTimePipe,
    RepoPipe,
    ShaPipe,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page">
      <header class="page-head">
        <div>
          <p class="eyebrow">Vue d'ensemble</p>
          <h1>Projets</h1>
        </div>
        <a matButton="filled" routerLink="/projects/new" class="press">
          <dh-icon name="add" />Nouveau projet
        </a>
      </header>

      @if (data.hasValue() && rows().length) {
        <dl class="summary" aria-label="Résumé">
          <div>
            <dt>Projets</dt>
            <dd class="num">{{ rows().length }}</dd>
          </div>
          <div class="running">
            <dt>En ligne</dt>
            <dd class="num">{{ counts().running }}</dd>
          </div>
          <div class="building">
            <dt>En cours</dt>
            <dd class="num">{{ counts().active }}</dd>
          </div>
          <div class="failed">
            <dt>Dernier en échec</dt>
            <dd class="num">{{ counts().failed }}</dd>
          </div>
        </dl>
      }

      <section class="section" aria-labelledby="projects-title">
        <header>
          <h2 id="projects-title">Tous les projets</h2>
          @if (data.isLoading() && data.hasValue()) {
            <span class="faint refresh" aria-live="polite">Actualisation…</span>
          }
        </header>

        @if (data.error() && !data.hasValue()) {
          <dh-state
            kind="error"
            [error]="error()"
            title="Impossible de charger les projets"
            (retry)="data.reload()"
          />
        } @else if (!data.hasValue()) {
          <dh-state kind="loading" [rows]="4" />
        } @else if (!rows().length) {
          <dh-state
            kind="empty"
            icon="deployed_code"
            title="Aucun projet pour l'instant"
            message="Un projet relie un dépôt GitHub public avec un Dockerfile à la racine. Chaque déploiement le clone, construit l'image et la lance."
          >
            <a matButton="filled" routerLink="/projects/new" class="press"
              >Créer le premier projet</a
            >
          </dh-state>
        } @else {
          <table class="table projects">
            <thead>
              <tr>
                <th scope="col">Projet</th>
                <th scope="col">Statut</th>
                <th scope="col">URL</th>
                <th scope="col">Dernier déploiement</th>
                <th scope="col"><span class="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody>
              @for (row of rows(); track row.project.id) {
                <tr class="clickable" (click)="open(row, $event)">
                  <td data-label="Projet">
                    <a class="name" [routerLink]="['/projects', row.project.id]">{{
                      row.project.name
                    }}</a>
                    <span class="sub mono faint"
                      >{{ row.project.repo_url | repo }} · {{ row.project.branch }}</span
                    >
                  </td>
                  <td data-label="Statut"><dh-status [status]="row.latest?.status" /></td>
                  <td data-label="URL">
                    @if (row.live?.url; as url) {
                      <a class="url mono" [href]="url" target="_blank" rel="noopener noreferrer">
                        {{ shortUrl(url) }}<dh-icon name="arrow_outward" />
                      </a>
                    } @else {
                      <span class="faint">Aucune</span>
                    }
                  </td>
                  <td data-label="Dernier">
                    @if (row.latest; as d) {
                      <a
                        class="last"
                        [routerLink]="['/deployments', d.id]"
                        [matTooltip]="d.created_at | datetime"
                      >
                        <span class="mono">#{{ d.id }}</span>
                        @if (d.commit_sha) {
                          <span class="mono faint">{{ d.commit_sha | sha }}</span>
                        }
                        <span class="muted num">{{ d.created_at | ago: clock.now() }}</span>
                      </a>
                    } @else {
                      <span class="faint">Jamais</span>
                    }
                  </td>
                  <td>
                    <a
                      matButton
                      [routerLink]="['/projects', row.project.id]"
                      class="go"
                      aria-label="Ouvrir {{ row.project.name }}"
                    >
                      Ouvrir<dh-icon name="chevron_right" />
                    </a>
                  </td>
                </tr>
              }
            </tbody>
          </table>
        }
      </section>
    </div>
  `,
  styles: `
    .summary {
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      margin: 0;
      border-top: 1px solid var(--line);
      border-bottom: 1px solid var(--line);
      > div {
        padding: var(--s-4);
        border-left: 1px solid var(--line);
      }
      > div:first-child {
        padding-left: 0;
        border-left: 0;
      }
      dt {
        font: 500 11px/1 var(--font-mono);
        letter-spacing: 0.06em;
        text-transform: uppercase;
        color: var(--text-3);
      }
      dd {
        margin: var(--s-2) 0 0;
        font-size: 26px;
        font-weight: 600;
        letter-spacing: -0.012em;
        line-height: 1;
      }
      dt::before {
        content: '';
        display: inline-block;
        width: 6px;
        height: 6px;
        margin-right: 7px;
        vertical-align: 1px;
        border-radius: 50%;
        background: var(--c, var(--text-3));
      }
      .running {
        --c: var(--st-running);
      }
      .building {
        --c: var(--st-building);
      }
      .failed {
        --c: var(--st-failed);
      }
    }
    .refresh {
      font-size: 12px;
    }
    .projects {
      margin-top: var(--s-3);
    }
    .name {
      display: block;
      font-weight: 600;
      text-decoration: none;
      &:hover {
        text-decoration: underline;
        text-underline-offset: 3px;
      }
    }
    .sub {
      display: block;
      margin-top: 2px;
      font-size: 12px;
    }
    .url {
      display: inline-flex;
      align-items: center;
      gap: 2px;
      color: var(--text);
      text-decoration: underline;
      text-decoration-color: var(--line-strong);
      text-underline-offset: 3px;
      .icon {
        font-size: 14px;
        color: var(--text-3);
      }
      &:hover {
        text-decoration-color: currentColor;
      }
    }
    .last {
      display: inline-flex;
      gap: var(--s-2);
      align-items: baseline;
      text-decoration: none;
      &:hover .mono:first-child {
        text-decoration: underline;
      }
    }
    .go .icon {
      margin-left: 2px;
      margin-right: -6px;
    }
    @media (max-width: 720px) {
      .summary {
        grid-template-columns: repeat(2, minmax(0, 1fr));
      }
      .summary > div:nth-child(odd) {
        padding-left: 0;
        border-left: 0;
      }
      .summary > div:nth-child(n + 3) {
        border-top: 1px solid var(--line);
      }
      .projects thead {
        display: none;
      }
      .projects tr {
        display: grid;
        grid-template-columns: 1fr auto;
        gap: var(--s-2) var(--s-3);
        padding: var(--s-4) 0;
        border-top: 1px solid var(--line);
      }
      .projects td {
        padding: 0;
        border: 0;
        text-align: left;
      }
      .projects td:first-child {
        grid-column: 1;
      }
      .projects td:nth-child(2) {
        grid-column: 2;
        grid-row: 1;
        justify-self: end;
      }
      .projects td:nth-child(3),
      .projects td:nth-child(4) {
        grid-column: 1 / -1;
      }
      .projects td:last-child {
        display: none;
      }
    }
  `,
})
export class DashboardPage {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  protected readonly clock = inject(Clock);

  protected readonly data = rxResource({ stream: () => this.api.overview() });
  protected readonly rows = computed<ProjectOverview[]>(() =>
    this.data.hasValue() ? this.data.value() : [],
  );
  protected readonly error = computed(() =>
    this.data.error() ? toUiError(this.data.error()) : null,
  );
  protected readonly counts = computed(() => {
    const is = (r: ProjectOverview, ...s: DeploymentStatus[]) =>
      !!r.latest && s.includes(r.latest.status);
    const rows = this.rows();
    return {
      running: rows.filter((r) => r.live).length,
      active: rows.filter((r) => is(r, ...ACTIVE_STATUSES)).length,
      failed: rows.filter((r) => is(r, 'failed')).length,
    };
  });

  constructor() {
    // Faster refresh while something is building.
    const stop = pollWhileVisible(
      () => this.data.reload(),
      () => (this.counts().active > 0 ? 3000 : 20000),
    );
    inject(DestroyRef).onDestroy(stop);
  }

  protected shortUrl(url: string): string {
    return url.replace(/^https?:\/\//, '');
  }

  /** Row click opens the project, unless the click was on a link inside it. */
  protected open(row: ProjectOverview, ev: MouseEvent): void {
    if ((ev.target as HTMLElement).closest('a, button')) return;
    void this.router.navigate(['/projects', row.project.id]);
  }
}
