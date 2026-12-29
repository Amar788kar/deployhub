// Package auth handles password hashing, JWT issuing and the initial admin.
// There is no public sign-up: the only account comes from the environment.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// Errors returned by the service.
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrUserNotFound       = errors.New("user not found")
)

// User is an account allowed to use the API.
type User struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// Store persists users.
type Store interface {
	GetByEmail(ctx context.Context, email string) (User, error) // ErrUserNotFound if absent
	Create(ctx context.Context, email, passwordHash string) (User, error)
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
}

// Service implements login and token checks.
type Service struct {
	store  Store
	secret []byte
	ttl    time.Duration
	now    func() time.Time
	cost   int
	// dummyHash is compared when the user does not exist, so that a login
	// takes the same time whether the email is known or not.
	dummyHash []byte
}

// issuer is the JWT "iss" claim.
const issuer = "deployhub"

// NewService builds a Service. bcryptCost 0 means bcrypt.DefaultCost.
func NewService(store Store, secret []byte, ttl time.Duration, bcryptCost int) (*Service, error) {
	if bcryptCost == 0 {
		bcryptCost = bcrypt.DefaultCost
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("deployhub-dummy-password"), bcryptCost)
	if err != nil {
		return nil, err
	}
	return &Service{store: store, secret: secret, ttl: ttl, now: time.Now, cost: bcryptCost, dummyHash: dummy}, nil
}

// HashPassword hashes a password with bcrypt.
func (s *Service) HashPassword(password string) (string, error) {
	if len(password) > 72 {
		return "", errors.New("password longer than 72 bytes")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	return string(h), err
}

// EnsureAdmin creates the admin account if it does not exist, or updates its
// password when ADMIN_PASSWORD changed. It is safe to call at every start.
func (s *Service) EnsureAdmin(ctx context.Context, email, password string) (created bool, err error) {
	email = normalizeEmail(email)
	u, err := s.store.GetByEmail(ctx, email)
	switch {
	case errors.Is(err, ErrUserNotFound):
		hash, err := s.HashPassword(password)
		if err != nil {
			return false, err
		}
		if _, err := s.store.Create(ctx, email, hash); err != nil {
			return false, fmt.Errorf("create admin: %w", err)
		}
		return true, nil
	case err != nil:
		return false, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) == nil {
		return false, nil
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return false, err
	}
	return false, s.store.UpdatePassword(ctx, u.ID, hash)
}

// Token is the login response.
type Token struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// Login checks the credentials and returns a signed JWT.
func (s *Service) Login(ctx context.Context, email, password string) (Token, error) {
	u, err := s.store.GetByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, ErrUserNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return Token{}, ErrInvalidCredentials
	}
	if err != nil {
		return Token{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return Token{}, ErrInvalidCredentials
	}
	return s.issue(u)
}

func (s *Service) issue(u User) (Token, error) {
	now := s.now()
	exp := now.Add(s.ttl)
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   strconv.FormatInt(u.ID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(exp),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return Token{}, err
	}
	return Token{AccessToken: signed, TokenType: "Bearer", ExpiresAt: exp.UTC()}, nil
}

// ParseToken validates a JWT and returns the user ID it was issued for.
func (s *Service) ParseToken(raw string) (int64, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return 0, ErrInvalidToken
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidToken
	}
	return id, nil
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
