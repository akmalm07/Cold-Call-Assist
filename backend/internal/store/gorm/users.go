package gormstore

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"cold-call-assist/backend/internal/model"
	"cold-call-assist/backend/internal/store"
	"cold-call-assist/backend/internal/user"
)

type UserStore struct {
	db *gorm.DB
}

func NewUserStore(db *gorm.DB) *UserStore {
	return &UserStore{db: db}
}

func (repository *UserStore) Create(ctx context.Context, account user.User) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&account).Error; err != nil {
			return err
		}
		_, err := Workspace(tx, account)
		return err
	})
}

// Workspace also provisions a personal workspace for accounts from the starter schema.
func Workspace(db *gorm.DB, account user.User) (string, error) {
	var membership model.OrganizationMembership
	err := db.Where("user_id = ? AND role = ?", account.ID, "admin").First(&membership).Error
	if err == nil || !errors.Is(err, gorm.ErrRecordNotFound) {
		return membership.OrganizationID, err
	}
	digest := sha256.Sum256([]byte(account.ID))
	return account.ID, db.Transaction(func(tx *gorm.DB) error {
		org := model.Organization{ID: account.ID, Slug: fmt.Sprintf("workspace-%x", digest[:12]), Name: "Personal workspace"}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&org).Error; err != nil {
			return err
		}
		member := model.OrganizationMembership{OrganizationID: org.ID, UserID: account.ID, Role: "admin"}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error
	})
}

func (repository *UserStore) FindByID(ctx context.Context, id string) (user.User, error) {
	return repository.find(ctx, user.User{ID: id})
}

func (repository *UserStore) FindByEmail(ctx context.Context, email string) (user.User, error) {
	return repository.find(ctx, user.User{Email: email})
}

func (repository *UserStore) Delete(ctx context.Context, id string) error {
	result := repository.db.WithContext(ctx).Where(&user.User{ID: id}).Delete(&user.User{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (repository *UserStore) find(ctx context.Context, filter user.User) (user.User, error) {
	var account user.User
	err := repository.db.WithContext(ctx).Where(&filter).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return user.User{}, store.ErrNotFound
	}
	return account, err
}
