package model

import (
	"time"

	"cold-call-assist/backend/internal/user"
)

type Organization struct {
	ID        string    `gorm:"primaryKey;size:24"`
	Slug      string    `gorm:"uniqueIndex;not null;size:120;check:organizations_slug_format,slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'"`
	Name      string    `gorm:"not null;size:120"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

type OrganizationMembership struct {
	OrganizationID string       `gorm:"primaryKey;size:24"`
	UserID         string       `gorm:"primaryKey;size:24;index"`
	Role           string       `gorm:"not null;size:20;check:organization_memberships_role,role IN ('owner', 'admin', 'member')"`
	CreatedAt      time.Time    `gorm:"not null"`
	Organization   Organization `gorm:"constraint:OnDelete:CASCADE;foreignKey:OrganizationID"`
	User           user.User    `gorm:"constraint:OnDelete:CASCADE;foreignKey:UserID"`
}

type File struct {
	ID              string       `gorm:"primaryKey;size:24"`
	OrganizationID  string       `gorm:"not null;size:24;index:files_organization_created_at_idx,priority:1"`
	CreatedByUserID *string      `gorm:"size:24"`
	StorageKey      string       `gorm:"uniqueIndex;not null;size:512"`
	OriginalName    string       `gorm:"not null;size:512"`
	ContentType     string       `gorm:"not null;size:255"`
	SizeBytes       int64        `gorm:"not null;check:files_size_bytes,size_bytes >= 0"`
	CreatedAt       time.Time    `gorm:"not null;index:files_organization_created_at_idx,priority:2,sort:desc"`
	Organization    Organization `gorm:"constraint:OnDelete:CASCADE;foreignKey:OrganizationID"`
	CreatedByUser   *user.User   `gorm:"constraint:OnDelete:SET NULL;foreignKey:CreatedByUserID"`
}

type BillingCustomer struct {
	OrganizationID   string       `gorm:"primaryKey;size:24"`
	StripeCustomerID string       `gorm:"uniqueIndex;not null;size:255"`
	CreatedAt        time.Time    `gorm:"not null"`
	UpdatedAt        time.Time    `gorm:"not null"`
	Organization     Organization `gorm:"constraint:OnDelete:CASCADE;foreignKey:OrganizationID"`
}

type Subscription struct {
	ID                   string `gorm:"primaryKey;size:24"`
	OrganizationID       string `gorm:"not null;size:24;index"`
	StripeSubscriptionID string `gorm:"uniqueIndex;not null;size:255"`
	StripePriceID        string `gorm:"not null;size:255"`
	Status               string `gorm:"not null;size:40"`
	CurrentPeriodEnd     *time.Time
	CancelAtPeriodEnd    bool         `gorm:"not null;default:false"`
	CreatedAt            time.Time    `gorm:"not null"`
	UpdatedAt            time.Time    `gorm:"not null"`
	Organization         Organization `gorm:"constraint:OnDelete:CASCADE;foreignKey:OrganizationID"`
}

type WebhookEvent struct {
	Provider    string    `gorm:"primaryKey;size:40"`
	EventID     string    `gorm:"primaryKey;size:255"`
	EventType   string    `gorm:"not null;size:255"`
	ProcessedAt time.Time `gorm:"not null"`
}

type AuditLog struct {
	ID             uint64        `gorm:"primaryKey;autoIncrement"`
	OrganizationID *string       `gorm:"size:24;index:idx_audit_log_organization_created_at,priority:1"`
	ActorUserID    *string       `gorm:"size:24"`
	Action         string        `gorm:"not null;size:255"`
	Metadata       string        `gorm:"type:jsonb;not null;default:'{}'"`
	CreatedAt      time.Time     `gorm:"not null;index:idx_audit_log_organization_created_at,priority:2,sort:desc"`
	Organization   *Organization `gorm:"constraint:OnDelete:SET NULL;foreignKey:OrganizationID"`
	ActorUser      *user.User    `gorm:"constraint:OnDelete:SET NULL;foreignKey:ActorUserID"`
}
