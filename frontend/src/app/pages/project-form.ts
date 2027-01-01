import { Icon } from '../shared/icon';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { rxResource, takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  AbstractControl,
  NonNullableFormBuilder,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { MatButton } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInput } from '@angular/material/input';
import { MatProgressSpinner } from '@angular/material/progress-spinner';
import { MatSnackBar } from '@angular/material/snack-bar';
import { Router, RouterLink } from '@angular/router';
import { of } from 'rxjs';
import { Api } from '../core/api';
import { toUiError } from '../core/errors';
import { ProjectInput } from '../core/models';
import { gitBranch, githubRepo, projectName } from '../core/validators';
import { StateView } from '../shared/state-view';

/** Create (/projects/new) and edit (/projects/:id/edit) a project. */
@Component({
  selector: 'dh-project-form',
  imports: [
    Icon,
    ReactiveFormsModule,
    RouterLink,
    MatFormFieldModule,
    MatInput,
    MatButton,
    MatProgressSpinner,
    StateView,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page narrow">
      <nav class="crumbs" aria-label="Fil d'Ariane">
        <a routerLink="/">Projets</a>
        @if (editing()) {
          <span aria-hidden="true">/</span>
          <a [routerLink]="['/projects', id()]">{{ existing.value()?.name ?? '…' }}</a>
        }
      </nav>
      <header class="page-head">
        <h1>{{ editing() ? 'Modifier le projet' : 'Nouveau projet' }}</h1>
      </header>

      @if (editing() && existing.error()) {
        <dh-state
          kind="error"
          [error]="loadError()"
          title="Projet introuvable ou indisponible"
          (retry)="existing.reload()"
        />
      } @else if (editing() && !existing.hasValue()) {
        <dh-state kind="loading" [rows]="4" />
      } @else {
        <form [formGroup]="form" (ngSubmit)="submit()" novalidate>
          <div class="field">
            <div class="help">
              <label for="f-name">Nom</label>
              <p class="faint">
                Minuscules, chiffres et tirets. Sert à nommer l'image et le conteneur.
              </p>
            </div>
            <mat-form-field appearance="outline">
              <input
                id="f-name"
                matInput
                formControlName="name"
                autocomplete="off"
                spellcheck="false"
                placeholder="api-catalogue"
              />
              @if (fieldError('name'); as msg) {
                <mat-error>{{ msg }}</mat-error>
              }
            </mat-form-field>
          </div>

          <div class="field">
            <div class="help">
              <label for="f-repo">Dépôt GitHub</label>
              <p class="faint">Dépôt public en HTTPS. Un Dockerfile doit se trouver à la racine.</p>
            </div>
            <mat-form-field appearance="outline">
              <input
                id="f-repo"
                matInput
                class="mono"
                formControlName="repo_url"
                autocomplete="off"
                spellcheck="false"
                placeholder="https://github.com/organisation/depot"
              />
              @if (fieldError('repo_url'); as msg) {
                <mat-error>{{ msg }}</mat-error>
              }
            </mat-form-field>
          </div>

          <div class="field split">
            <div class="help">
              <label for="f-branch">Branche et port</label>
              <p class="faint">
                Branche à déployer, et port sur lequel l'application écoute dans le conteneur.
              </p>
            </div>
            <div class="pair">
              <mat-form-field appearance="outline">
                <mat-label>Branche</mat-label>
                <input
                  id="f-branch"
                  matInput
                  class="mono"
                  formControlName="branch"
                  autocomplete="off"
                  spellcheck="false"
                />
                @if (fieldError('branch'); as msg) {
                  <mat-error>{{ msg }}</mat-error>
                }
              </mat-form-field>
              <mat-form-field appearance="outline">
                <mat-label>Port</mat-label>
                <input
                  matInput
                  class="mono"
                  type="number"
                  inputmode="numeric"
                  min="1"
                  max="65535"
                  formControlName="container_port"
                />
                @if (fieldError('container_port'); as msg) {
                  <mat-error>{{ msg }}</mat-error>
                }
              </mat-form-field>
            </div>
          </div>

          @if (formError()) {
            <p class="error" role="alert"><dh-icon name="error" />{{ formError() }}</p>
          }

          <div class="actions">
            <a matButton [routerLink]="editing() ? ['/projects', id()] : ['/']">Annuler</a>
            <button matButton="filled" type="submit" class="press" [disabled]="pending()">
              @if (pending()) {
                <mat-progress-spinner
                  mode="indeterminate"
                  diameter="16"
                  strokeWidth="2"
                  aria-label="Enregistrement"
                />
              }
              {{ editing() ? 'Enregistrer' : 'Créer le projet' }}
            </button>
          </div>
          @if (editing()) {
            <p class="faint note">Les modifications s'appliquent au prochain déploiement.</p>
          }
        </form>
      }
    </div>
  `,
  styles: `
    .narrow {
      width: min(860px, 100%);
    }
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
    form {
      border-top: 1px solid var(--line);
    }
    .field {
      display: grid;
      grid-template-columns: minmax(0, 260px) minmax(0, 1fr);
      gap: var(--s-5);
      padding: var(--s-5) 0 var(--s-3);
      border-bottom: 1px solid var(--line);
    }
    label {
      font-weight: 600;
    }
    .help p {
      margin: var(--s-1) 0 0;
      font-size: 13px;
      max-width: 34ch;
    }
    mat-form-field {
      width: 100%;
    }
    .pair {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 140px;
      gap: var(--s-3);
    }
    .actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--s-2);
      padding-top: var(--s-5);
      button {
        min-width: 148px;
      }
      mat-progress-spinner {
        margin-right: var(--s-2);
        --mat-progress-spinner-active-indicator-color: currentColor;
      }
    }
    .note {
      text-align: right;
      font-size: 13px;
      margin: var(--s-3) 0 0;
    }
    .error {
      display: flex;
      gap: var(--s-2);
      align-items: center;
      margin: var(--s-4) 0 0;
      padding: var(--s-2) var(--s-3);
      border-radius: var(--r-sm);
      background: color-mix(in oklch, var(--st-failed) 10%, transparent);
      color: color-mix(in oklch, var(--st-failed) 80%, var(--text));
    }
    @media (max-width: 720px) {
      .field {
        grid-template-columns: 1fr;
        gap: var(--s-2);
      }
      .help p {
        max-width: none;
      }
      .actions {
        justify-content: flex-start;
        flex-direction: row-reverse;
      }
      .note {
        text-align: left;
      }
    }
  `,
})
export class ProjectFormPage {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly snack = inject(MatSnackBar);
  private readonly fb = inject(NonNullableFormBuilder);

  /** Route param, present only in edit mode. */
  readonly id = input<string>();
  protected readonly editing = computed(() => this.id() !== undefined);

  protected readonly existing = rxResource({
    params: () => this.id(),
    stream: ({ params }) => (params ? this.api.getProject(Number(params)) : of(undefined)),
  });
  protected readonly loadError = computed(() =>
    this.existing.error() ? toUiError(this.existing.error()) : null,
  );

  protected readonly form = this.fb.group({
    name: ['', [Validators.required, projectName]],
    repo_url: ['', [Validators.required, githubRepo]],
    branch: ['main', [Validators.required, gitBranch]],
    container_port: [3000, [Validators.required, Validators.min(1), Validators.max(65535)]],
  });

  protected readonly pending = signal(false);
  protected readonly formError = signal<string | null>(null);
  /** Field messages from a 422, cleared when the field changes. */
  private readonly serverErrors = signal<Record<string, string>>({});

  constructor() {
    effect(() => {
      const p = this.existing.value();
      if (p) {
        this.form.reset({
          name: p.name,
          repo_url: p.repo_url,
          branch: p.branch,
          container_port: p.container_port,
        });
      }
    });
    // A server message for a field goes away as soon as that field is edited.
    for (const key of Object.keys(this.form.controls) as (keyof ProjectInput)[]) {
      const control: AbstractControl = this.form.controls[key];
      control.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => {
        if (this.serverErrors()[key]) {
          this.serverErrors.update(({ [key]: _, ...rest }) => rest);
          control.updateValueAndValidity({ emitEvent: false });
        }
      });
    }
  }

  protected fieldError(key: keyof ProjectInput): string | null {
    const c = this.form.controls[key];
    if (!c.touched && !c.dirty) return null;
    if (c.hasError('server')) return c.getError('server') as string;
    if (c.hasError('required')) return 'Champ obligatoire.';
    const messages: Record<string, string> = {
      projectName:
        '1 à 63 caractères : minuscules, chiffres ou tirets, sans tiret au début ni à la fin.',
      githubRepo: 'Format attendu : https://github.com/<propriétaire>/<dépôt>',
      gitBranch: 'Nom de branche invalide.',
      min: 'Entre 1 et 65535.',
      max: 'Entre 1 et 65535.',
    };
    for (const [k, msg] of Object.entries(messages)) if (c.hasError(k)) return msg;
    return null;
  }

  protected submit(): void {
    this.formError.set(null);
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    const v = this.form.getRawValue();
    const input: ProjectInput = {
      name: v.name.trim().toLowerCase(),
      repo_url: v.repo_url.trim(),
      branch: v.branch.trim(),
      container_port: Number(v.container_port),
    };
    this.pending.set(true);
    const id = this.id();
    const call = id ? this.api.updateProject(Number(id), input) : this.api.createProject(input);
    call.subscribe({
      next: (p) => {
        this.snack.open(id ? 'Projet enregistré' : 'Projet créé', undefined);
        void this.router.navigate(['/projects', p.id]);
      },
      error: (err: unknown) => {
        this.pending.set(false);
        const e = toUiError(err);
        if (e.status === 422 && Object.keys(e.fields).length) {
          this.serverErrors.set(e.fields);
          for (const [k, msg] of Object.entries(e.fields)) {
            const c = this.form.get(k);
            c?.setErrors({ ...(c.errors ?? {}), server: capitalize(msg) });
            c?.markAsTouched();
          }
          this.formError.set('Corrigez les champs signalés.');
        } else if (e.status === 409) {
          this.form.controls.name.setErrors({ server: 'Un projet porte déjà ce nom.' });
          this.form.controls.name.markAsTouched();
          this.formError.set(null);
        } else {
          this.formError.set(e.message);
        }
      },
    });
  }
}

function capitalize(s: string): string {
  return s ? s[0].toUpperCase() + s.slice(1) + (s.endsWith('.') ? '' : '.') : s;
}
