package store

import (
	"context"
	"errors"

	"cold-call-assist/backend/internal/user"
)

var ErrNotFound = errors.New("record not found")

type UserStore interface {
	Create(ctx context.Context, user user.User) error
	FindByID(ctx context.Context, id string) (user.User, error)
	FindByEmail(ctx context.Context, email string) (user.User, error)
	Delete(ctx context.Context, id string) error
}
