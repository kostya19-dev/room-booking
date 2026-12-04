package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kostya19-dev/room-booking/internal/auth"
)

func (s *Store) CreateUser(ctx context.Context, email, passwordHash, role string) (auth.User, error) {
	var user auth.User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, role) VALUES ($1, $2, $3)
		RETURNING id, email, role, created_at`, email, passwordHash, role).
		Scan(&user.ID, &user.Email, &user.Role, &user.CreatedAt)
	if errorCode(err) == "23505" {
		return auth.User{}, auth.ErrEmailTaken
	}
	return user, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (auth.Account, error) {
	var account auth.Account
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, role, created_at, password_hash FROM users WHERE email = $1`, email).
		Scan(&account.ID, &account.Email, &account.Role, &account.CreatedAt, &account.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Account{}, auth.ErrUserNotFound
	}
	return account, err
}

func (s *Store) UserByID(ctx context.Context, id int64) (auth.User, error) {
	var user auth.User
	err := s.pool.QueryRow(ctx, "SELECT id, email, role, created_at FROM users WHERE id = $1", id).
		Scan(&user.ID, &user.Email, &user.Role, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrUserNotFound
	}
	return user, err
}

func (s *Store) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	result, err := s.pool.Exec(ctx, "UPDATE users SET password_hash = $2 WHERE id = $1", id, passwordHash)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return auth.ErrUserNotFound
	}
	return nil
}
