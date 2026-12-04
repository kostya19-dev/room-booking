package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidInput = errors.New("valid email and password of 8 to 72 bytes are required")
	ErrEmailTaken   = errors.New("email is already registered")
	ErrCredentials  = errors.New("invalid email or password")
	ErrUnauthorized = errors.New("authentication required")
	ErrUserNotFound = errors.New("user not found")
)

type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type Account struct {
	User
	PasswordHash string
}

type Repository interface {
	CreateUser(context.Context, string, string, string) (User, error)
	UserByEmail(context.Context, string) (Account, error)
	UserByID(context.Context, int64) (User, error)
	UpdatePassword(context.Context, int64, string) error
}

type Session struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
	User        User      `json:"user"`
}

type Service struct {
	repo      Repository
	tokens    *Tokens
	dummyHash []byte
}

func New(repo Repository, tokens *Tokens) (*Service, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte("unused-login-password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, tokens: tokens, dummyHash: hash}, nil
}

func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	return s.create(ctx, email, password, "user")
}

func (s *Service) CreateAdmin(ctx context.Context, email, password string) (User, error) {
	return s.create(ctx, email, password, "admin")
}

func (s *Service) create(ctx context.Context, email, password, role string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || len(password) < 8 || len(password) > 72 {
		return User{}, ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	return s.repo.CreateUser(ctx, email, string(hash), role)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 254 || len(password) > 72 {
		return Session{}, ErrCredentials
	}
	account, err := s.repo.UserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return Session{}, ErrCredentials
	}
	if err != nil {
		return Session{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return Session{}, ErrCredentials
	}
	token, expires, err := s.tokens.Issue(account.ID)
	if err != nil {
		return Session{}, err
	}
	return Session{AccessToken: token, TokenType: "Bearer", ExpiresAt: expires, User: account.User}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	id, err := s.tokens.Parse(token)
	if err != nil {
		return User{}, ErrUnauthorized
	}
	user, err := s.repo.UserByID(ctx, id)
	if errors.Is(err, ErrUserNotFound) {
		return User{}, ErrUnauthorized
	}
	return user, err
}

func (s *Service) ChangePassword(ctx context.Context, user User, current, next string) error {
	if len(next) < 8 || len(next) > 72 {
		return ErrInvalidInput
	}
	account, err := s.repo.UserByEmail(ctx, user.Email)
	if errors.Is(err, ErrUserNotFound) {
		return ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if len(current) > 72 || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(current)) != nil {
		return ErrCredentials
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.UpdatePassword(ctx, account.ID, string(hash))
}
