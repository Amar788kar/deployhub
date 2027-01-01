import { HttpClient, HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { computed, inject, Injectable, signal } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { catchError, Observable, tap, throwError } from 'rxjs';
import { API_BASE } from './config';
import { Token } from './models';

const STORAGE_KEY = 'deployhub.session';

interface Session {
  token: string;
  expiresAt: number; // epoch ms
}

function readSession(storage: Storage | undefined): Session | null {
  try {
    const raw = storage?.getItem(STORAGE_KEY);
    if (!raw) return null;
    const s = JSON.parse(raw) as Partial<Session>;
    if (typeof s.token !== 'string' || typeof s.expiresAt !== 'number') return null;
    return s.expiresAt > Date.now() ? (s as Session) : null;
  } catch {
    return null;
  }
}

/** Holds the JWT. The API has a single admin account and no refresh token. */
@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  private readonly storage = typeof localStorage === 'undefined' ? undefined : localStorage;
  private readonly session = signal<Session | null>(readSession(this.storage));
  private expiryTimer: ReturnType<typeof setTimeout> | undefined;

  readonly token = computed(() => this.session()?.token ?? null);
  readonly isLoggedIn = computed(() => this.session() !== null);

  constructor() {
    this.scheduleExpiry();
  }

  login(email: string, password: string): Observable<Token> {
    return this.http.post<Token>(`${API_BASE}/auth/login`, { email, password }).pipe(
      tap((t) => {
        const s: Session = { token: t.access_token, expiresAt: Date.parse(t.expires_at) };
        this.storage?.setItem(STORAGE_KEY, JSON.stringify(s));
        this.session.set(s);
        this.scheduleExpiry();
      }),
    );
  }

  /** Clears the session. With a reason, the login page explains why. */
  logout(reason?: 'expired'): void {
    this.storage?.removeItem(STORAGE_KEY);
    this.session.set(null);
    clearTimeout(this.expiryTimer);
    void this.router.navigate(['/login'], {
      queryParams: { reason, next: reason ? this.router.url : undefined },
    });
  }

  private scheduleExpiry(): void {
    clearTimeout(this.expiryTimer);
    const s = this.session();
    if (!s) return;
    // setTimeout caps at ~24.8 days; JWT_TTL is hours.
    const ms = Math.min(s.expiresAt - Date.now(), 2 ** 31 - 1);
    this.expiryTimer = setTimeout(() => this.logout('expired'), Math.max(ms, 0));
  }
}

/** Adds the bearer token to API calls and logs out on 401. */
export const authInterceptor: HttpInterceptorFn = (req, next) => {
  const auth = inject(AuthService);
  const isApi = req.url.startsWith(API_BASE + '/');
  const isLogin = req.url === `${API_BASE}/auth/login`;
  const token = auth.token();
  const authed =
    isApi && !isLogin && token
      ? req.clone({ setHeaders: { Authorization: `Bearer ${token}` } })
      : req;

  return next(authed).pipe(
    catchError((err: unknown) => {
      if (err instanceof HttpErrorResponse && err.status === 401 && isApi && !isLogin) {
        auth.logout('expired');
      }
      return throwError(() => err);
    }),
  );
};

/** Sends anonymous visitors to /login, keeping the page they asked for. */
export const authGuard: CanActivateFn = (_route, state) => {
  const auth = inject(AuthService);
  if (auth.isLoggedIn()) return true;
  return inject(Router).createUrlTree(['/login'], { queryParams: { next: state.url } });
};

/** Keeps logged-in users away from /login. */
export const guestGuard: CanActivateFn = () =>
  inject(AuthService).isLoggedIn() ? inject(Router).createUrlTree(['/']) : true;
