import { Icon } from '../shared/icon';
import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { NonNullableFormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButton, MatIconButton } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInput } from '@angular/material/input';
import { MatProgressSpinner } from '@angular/material/progress-spinner';
import { Router } from '@angular/router';
import { AuthService } from '../core/auth';
import { toUiError } from '../core/errors';

/** Only same-app paths are allowed as a post-login redirect. */
export function safeNext(next: string | undefined): string {
  return next && next.startsWith('/') && !next.startsWith('//') && !next.startsWith('/login')
    ? next
    : '/';
}

@Component({
  selector: 'dh-login',
  imports: [
    Icon,
    ReactiveFormsModule,
    MatFormFieldModule,
    MatInput,
    MatButton,
    MatIconButton,
    MatProgressSpinner,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="frame">
      <section class="panel" aria-labelledby="login-title">
        <div class="brand">
          <span class="mark" aria-hidden="true"><span></span></span>
          <span class="word">deployhub</span>
        </div>
        <h1 id="login-title">Connexion</h1>
        <p class="muted lead">Accès administrateur à votre plateforme de déploiement.</p>

        @if (reason() === 'expired') {
          <p class="notice" role="status">
            <dh-icon name="schedule" />
            Votre session a expiré. Reconnectez-vous pour continuer.
          </p>
        }

        <form [formGroup]="form" (ngSubmit)="submit()" novalidate>
          <mat-form-field appearance="outline">
            <mat-label>E-mail</mat-label>
            <input matInput type="email" formControlName="email" autocomplete="username" required />
            @if (form.controls.email.hasError('required')) {
              <mat-error>Saisissez votre e-mail.</mat-error>
            } @else if (form.controls.email.hasError('email')) {
              <mat-error>Cet e-mail n'est pas valide.</mat-error>
            }
          </mat-form-field>

          <mat-form-field appearance="outline">
            <mat-label>Mot de passe</mat-label>
            <input
              matInput
              [type]="showPassword() ? 'text' : 'password'"
              formControlName="password"
              autocomplete="current-password"
              required
            />
            <button
              matIconButton
              matSuffix
              type="button"
              (click)="showPassword.set(!showPassword())"
              [attr.aria-label]="
                showPassword() ? 'Masquer le mot de passe' : 'Afficher le mot de passe'
              "
              [attr.aria-pressed]="showPassword()"
            >
              <dh-icon [name]="showPassword() ? 'visibility_off' : 'visibility'" />
            </button>
            @if (form.controls.password.hasError('required')) {
              <mat-error>Saisissez votre mot de passe.</mat-error>
            }
          </mat-form-field>

          @if (error()) {
            <p class="error" role="alert"><dh-icon name="error" />{{ error() }}</p>
          }

          <button matButton="filled" type="submit" class="submit press" [disabled]="pending()">
            @if (pending()) {
              <mat-progress-spinner
                mode="indeterminate"
                diameter="16"
                strokeWidth="2"
                aria-label="Connexion en cours"
              />
            }
            Se connecter
          </button>
        </form>
      </section>

      <aside class="aside" aria-hidden="true">
        <pre class="mono"><span class="faint">$</span> git push origin main
<span class="faint">→</span> clone   <span class="ok">ok</span>  0.8 s
<span class="faint">→</span> build   <span class="ok">ok</span>  41 s
<span class="faint">→</span> health  <span class="ok">ok</span>  200
<span class="faint">→</span> <span class="accent">en ligne</span>  127.0.0.1:49162</pre>
      </aside>
    </div>
  `,
  styles: `
    :host {
      display: block;
      min-height: 100%;
    }
    .frame {
      display: grid;
      grid-template-columns: minmax(0, 440px) minmax(0, 1fr);
      min-height: 100vh;
    }
    .panel {
      display: flex;
      flex-direction: column;
      justify-content: center;
      padding: var(--s-7) var(--s-6);
    }
    .brand {
      display: inline-flex;
      align-items: center;
      gap: 10px;
      margin-bottom: var(--s-7);
    }
    .mark {
      display: grid;
      place-items: center;
      width: 24px;
      height: 24px;
      border-radius: var(--r-xs);
      border: 1px solid var(--line-strong);
      span {
        width: 9px;
        height: 9px;
        border-radius: 2px;
        background: var(--accent);
      }
    }
    .word {
      font: 600 16px/1 var(--font-mono);
      letter-spacing: -0.02em;
    }
    h1 {
      font-size: 28px;
      letter-spacing: -0.012em;
    }
    .lead {
      margin: var(--s-2) 0 var(--s-5);
    }
    form {
      display: flex;
      flex-direction: column;
      gap: var(--s-1);
    }
    mat-form-field {
      width: 100%;
    }
    .submit {
      align-self: flex-start;
      min-width: 148px;
      height: 40px;
      margin-top: var(--s-2);
      mat-progress-spinner {
        margin-right: var(--s-2);
        --mat-progress-spinner-active-indicator-color: currentColor;
      }
    }
    .notice,
    .error {
      display: flex;
      align-items: center;
      gap: var(--s-2);
      margin: 0 0 var(--s-4);
      padding: var(--s-2) var(--s-3);
      border-radius: var(--r-sm);
    }
    .notice {
      background: var(--surface-2);
      color: var(--text-2);
    }
    .error {
      margin: 0 0 var(--s-2);
      background: color-mix(in oklch, var(--st-failed) 10%, transparent);
      color: color-mix(in oklch, var(--st-failed) 80%, var(--text));
      .icon {
        font-size: 18px;
      }
    }
    .aside {
      display: flex;
      align-items: center;
      justify-content: center;
      padding: var(--s-7);
      background: var(--console);
      color: oklch(0.86 0.006 230);
      border-left: 1px solid var(--line);
    }
    pre {
      margin: 0;
      font-size: 15px;
      line-height: 2.1;
      animation: rise 600ms var(--ease-out) both;
    }
    .ok {
      color: oklch(0.8 0.14 155);
    }
    .accent {
      color: oklch(0.97 0.004 230);
      font-weight: 600;
    }
    @keyframes rise {
      from {
        opacity: 0;
        transform: translateY(8px);
      }
    }
    @media (max-width: 860px) {
      .frame {
        grid-template-columns: 1fr;
      }
      .aside {
        display: none;
      }
      .panel {
        padding: var(--s-6) var(--s-4);
        justify-content: flex-start;
        max-width: 440px;
      }
      .brand {
        margin-bottom: var(--s-6);
      }
    }
  `,
})
export class LoginPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly fb = inject(NonNullableFormBuilder);

  readonly next = input<string>();
  readonly reason = input<string>();

  protected readonly form = this.fb.group({
    email: ['', [Validators.required, Validators.email]],
    password: ['', Validators.required],
  });
  protected readonly pending = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly showPassword = signal(false);

  protected submit(): void {
    this.error.set(null);
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    this.pending.set(true);
    const { email, password } = this.form.getRawValue();
    this.auth.login(email.trim(), password).subscribe({
      next: () => void this.router.navigateByUrl(safeNext(this.next())),
      error: (err: unknown) => {
        this.pending.set(false);
        const e = toUiError(err);
        this.error.set(e.status === 401 ? 'E-mail ou mot de passe incorrect.' : e.message);
      },
    });
  }
}
