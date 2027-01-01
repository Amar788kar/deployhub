import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, UrlTree } from '@angular/router';
import { authGuard, authInterceptor, AuthService } from './auth';
import { safeNext } from '../pages/login';

describe('auth', () => {
  let http: HttpClient;
  let ctrl: HttpTestingController;
  let auth: AuthService;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpClient);
    ctrl = TestBed.inject(HttpTestingController);
    auth = TestBed.inject(AuthService);
  });

  afterEach(() => ctrl.verify());

  function login(): void {
    auth.login('admin@example.test', 'secret').subscribe();
    ctrl.expectOne('/api/auth/login').flush({
      access_token: 'jwt-1',
      token_type: 'Bearer',
      expires_at: new Date(Date.now() + 3_600_000).toISOString(),
    });
  }

  it('stores the session on login', () => {
    login();
    expect(auth.isLoggedIn()).toBe(true);
    expect(auth.token()).toBe('jwt-1');
    expect(localStorage.getItem('deployhub.session')).toContain('jwt-1');
  });

  it('does not send a token to the login endpoint', () => {
    auth.login('a@b.test', 'x').subscribe({ error: () => undefined });
    const req = ctrl.expectOne('/api/auth/login');
    expect(req.request.headers.has('Authorization')).toBe(false);
    req.flush(
      { error: { code: 'unauthorized', message: 'invalid credentials' } },
      { status: 401, statusText: 'Unauthorized' },
    );
    expect(auth.isLoggedIn()).toBe(false);
  });

  it('adds the bearer token to API calls only', () => {
    login();
    http.get('/api/projects').subscribe();
    expect(ctrl.expectOne('/api/projects').request.headers.get('Authorization')).toBe(
      'Bearer jwt-1',
    );
    http.get('https://example.test/other').subscribe();
    expect(ctrl.expectOne('https://example.test/other').request.headers.has('Authorization')).toBe(
      false,
    );
  });

  it('logs out on 401 from the API', () => {
    login();
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    http.get('/api/projects').subscribe({ error: () => undefined });
    ctrl.expectOne('/api/projects').flush(null, { status: 401, statusText: 'Unauthorized' });
    expect(auth.isLoggedIn()).toBe(false);
    expect(localStorage.getItem('deployhub.session')).toBeNull();
    expect(nav).toHaveBeenCalledWith(
      ['/login'],
      expect.objectContaining({ queryParams: expect.objectContaining({ reason: 'expired' }) }),
    );
  });

  it('ignores an expired stored session', () => {
    localStorage.setItem(
      'deployhub.session',
      JSON.stringify({ token: 'old', expiresAt: Date.now() - 1000 }),
    );
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    expect(TestBed.inject(AuthService).isLoggedIn()).toBe(false);
  });

  it('guard redirects anonymous users to /login with next', () => {
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as never, { url: '/projects/3' } as never),
    );
    expect(result instanceof UrlTree).toBe(true);
    expect((result as UrlTree).toString()).toBe('/login?next=%2Fprojects%2F3');
  });

  it('guard lets signed-in users through', () => {
    login();
    expect(TestBed.runInInjectionContext(() => authGuard({} as never, { url: '/' } as never))).toBe(
      true,
    );
  });
});

describe('safeNext', () => {
  it('keeps in-app paths and rejects the rest', () => {
    expect(safeNext('/projects/2')).toBe('/projects/2');
    expect(safeNext(undefined)).toBe('/');
    expect(safeNext('https://evil.test')).toBe('/');
    expect(safeNext('//evil.test')).toBe('/');
    expect(safeNext('/login?next=/')).toBe('/');
  });
});
