package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type memStore struct {
	mu     sync.Mutex
	users  map[string]User
	nextID int64
}

func newMemStore() *memStore { return &memStore{users: map[string]User{}} }

func (m *memStore) GetByEmail(_ context.Context, email string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[email]
	if !ok {
		return User{}, ErrUserNotFound
	}
	return u, nil
}

func (m *memStore) Create(_ context.Context, email, hash string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	u := User{ID: m.nextID, Email: email, PasswordHash: hash, CreatedAt: time.Now()}
	m.users[email] = u
	return u, nil
}

func (m *memStore) UpdatePassword(_ context.Context, id int64, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, u := range m.users {
		if u.ID == id {
			u.PasswordHash = hash
			m.users[k] = u
		}
	}
	return nil
}

var secret = []byte("test-secret-0123456789-abcdefghijklmnop")

func newTestService(t *testing.T) (*Service, *memStore) {
	t.Helper()
	st := newMemStore()
	svc, err := NewService(st, secret, time.Hour, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st
}

const adminPass = "correct-horse-battery"

func TestEnsureAdminCreatesOnceAndRotatesPassword(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()

	created, err := svc.EnsureAdmin(ctx, " Admin@Example.com ", adminPass)
	if err != nil || !created {
		t.Fatalf("first call: created=%v err=%v", created, err)
	}
	created, err = svc.EnsureAdmin(ctx, "admin@example.com", adminPass)
	if err != nil || created {
		t.Fatalf("second call: created=%v err=%v", created, err)
	}
	if len(st.users) != 1 {
		t.Fatalf("want 1 user, got %d", len(st.users))
	}
	u := st.users["admin@example.com"]
	if u.PasswordHash == adminPass {
		t.Fatal("password stored in clear")
	}

	if _, err := svc.EnsureAdmin(ctx, "admin@example.com", "a-brand-new-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "admin@example.com", adminPass); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still accepted: %v", err)
	}
	if _, err := svc.Login(ctx, "admin@example.com", "a-brand-new-password"); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.EnsureAdmin(ctx, "admin@example.com", adminPass); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, email, pass string
		wantErr           error
	}{
		{"valid", "admin@example.com", adminPass, nil},
		{"email case and spaces ignored", "  ADMIN@example.com", adminPass, nil},
		{"wrong password", "admin@example.com", "nope", ErrInvalidCredentials},
		{"unknown user", "ghost@example.com", adminPass, ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok, err := svc.Login(ctx, tt.email, tt.pass)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if tok.TokenType != "Bearer" || tok.AccessToken == "" {
				t.Fatalf("bad token %+v", tok)
			}
			id, err := svc.ParseToken(tok.AccessToken)
			if err != nil || id != 1 {
				t.Fatalf("ParseToken = %d, %v", id, err)
			}
		})
	}
}

func TestParseTokenRejects(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.EnsureAdmin(context.Background(), "admin@example.com", adminPass); err != nil {
		t.Fatal(err)
	}
	valid, err := svc.Login(context.Background(), "admin@example.com", adminPass)
	if err != nil {
		t.Fatal(err)
	}

	sign := func(method jwt.SigningMethod, key any, claims jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	now := time.Now()
	good := jwt.RegisteredClaims{
		Issuer: issuer, Subject: "1",
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
	}
	expired := good
	expired.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute))
	noExp := good
	noExp.ExpiresAt = nil
	wrongIss := good
	wrongIss.Issuer = "someone-else"
	badSub := good
	badSub.Subject = "abc"

	cases := map[string]string{
		"garbage":          "not-a-jwt",
		"tampered":         valid.AccessToken[:len(valid.AccessToken)-2] + "xx",
		"other secret":     sign(jwt.SigningMethodHS256, []byte("another-secret-another-secret-12345"), good),
		"alg none":         sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, good),
		"HS512 not HS256":  sign(jwt.SigningMethodHS512, secret, good),
		"expired":          sign(jwt.SigningMethodHS256, secret, expired),
		"no expiry":        sign(jwt.SigningMethodHS256, secret, noExp),
		"wrong issuer":     sign(jwt.SigningMethodHS256, secret, wrongIss),
		"non numeric user": sign(jwt.SigningMethodHS256, secret, badSub),
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.ParseToken(tok); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("err = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestMiddleware(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.EnsureAdmin(context.Background(), "admin@example.com", adminPass); err != nil {
		t.Fatal(err)
	}
	tok, _ := svc.Login(context.Background(), "admin@example.com", adminPass)

	h := svc.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserID(r.Context())
		if !ok || id != 1 {
			t.Errorf("user id = %d, %v", id, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	for name, tc := range map[string]struct {
		header string
		want   int
	}{
		"no header":    {"", http.StatusUnauthorized},
		"basic auth":   {"Basic YWRtaW46cGFzcw==", http.StatusUnauthorized},
		"empty bearer": {"Bearer ", http.StatusUnauthorized},
		"bad token":    {"Bearer abc.def.ghi", http.StatusUnauthorized},
		"valid":        {"Bearer " + tok.AccessToken, http.StatusNoContent},
		"lower scheme": {"bearer " + tok.AccessToken, http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/projects", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusUnauthorized && !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
				t.Fatalf("body = %s", rec.Body)
			}
		})
	}
}

func TestLoginHandler(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.EnsureAdmin(context.Background(), "admin@example.com", adminPass); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"ok":             {`{"email":"admin@example.com","password":"` + adminPass + `"}`, http.StatusOK},
		"wrong password": {`{"email":"admin@example.com","password":"bad"}`, http.StatusUnauthorized},
		"missing fields": {`{}`, http.StatusUnprocessableEntity},
		"unknown field":  {`{"email":"a","password":"b","admin":true}`, http.StatusBadRequest},
		"not json":       {`hello`, http.StatusBadRequest},
		"empty body":     {``, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			svc.LoginHandler(rec, httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(tc.body)))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tc.want, rec.Body)
			}
			if tc.want == http.StatusOK {
				var tok Token
				if err := json.Unmarshal(rec.Body.Bytes(), &tok); err != nil || tok.AccessToken == "" {
					t.Fatalf("bad body %s", rec.Body)
				}
			}
		})
	}
}
