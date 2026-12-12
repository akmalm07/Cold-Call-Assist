package user

import (
	"strings"
	"time"
)

type User struct {
	ID           string    `json:"id" gorm:"primaryKey;size:24"`
	Email        string    `json:"email" gorm:"uniqueIndex;not null;size:320"`
	Name         string    `json:"name" gorm:"not null;default:'';size:120"`
	PasswordHash string    `json:"-" gorm:"not null"`
	CreatedAt    time.Time `json:"-" gorm:"not null"`
	UpdatedAt    time.Time `json:"-" gorm:"not null"`
}

type Registration struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type Login struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (input *Registration) Normalize() {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Name = strings.TrimSpace(input.Name)
}

func (input *Login) Normalize() {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
}
