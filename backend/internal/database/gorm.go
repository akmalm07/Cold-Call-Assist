package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cold-call-assist/backend/internal/model"
	"cold-call-assist/backend/internal/user"
)

func Open(databaseURL string) (*gorm.DB, error) {
	sqlLogger := logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
		SlowThreshold: 200 * time.Millisecond, LogLevel: logger.Warn,
		IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
	})
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{Logger: sqlLogger})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return db, nil
}

// Migrate creates new tables, columns, indexes, and constraints described by
// the models. Review breaking schema changes before relying on AutoMigrate.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&user.User{},
		&model.Organization{},
		&model.OrganizationMembership{},
		&model.File{},
		&model.BillingCustomer{},
		&model.Subscription{},
		&model.WebhookEvent{},
		&model.AuditLog{},
		&model.Call{},
		&model.TranscriptSegment{},
		&model.FollowUp{},
	)
}
