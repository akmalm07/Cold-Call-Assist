package model

import (
	"time"

	"cold-call-assist/backend/internal/user"
)

type Call struct {
	ID             string       `gorm:"primaryKey;size:36" json:"id"`
	OrganizationID string       `gorm:"not null;size:24;index:idx_calls_workspace,priority:1" json:"-"`
	AgentID        string       `gorm:"not null;size:24;index" json:"-"`
	Organization   Organization `gorm:"constraint:OnDelete:CASCADE;foreignKey:OrganizationID" json:"-"`
	Agent          user.User    `gorm:"constraint:OnDelete:CASCADE;foreignKey:AgentID" json:"-"`
	Name           string       `json:"name"`
	Number         string       `json:"number"`
	Objective      string       `json:"objective"`
	Status         string       `gorm:"index" json:"status"`
	Capture        string       `json:"capture"`
	Outcome        string       `json:"outcome"`
	Notes          string       `json:"notes"`
	Suggestion     string       `json:"suggestion"`
	SuggestionID   string       `json:"suggestionSource,omitempty"`
	SuggestionBy   string       `json:"suggestionBy"`
	Recap          string       `json:"recap"`
	NextStep       string       `json:"nextStep"`
	Issue          string       `json:"issue,omitempty"`
	BrowserLeg     *string      `gorm:"uniqueIndex" json:"-"`
	PhoneLeg       *string      `gorm:"uniqueIndex" json:"-"`
	PhoneLegID     *string      `gorm:"uniqueIndex" json:"-"`
	RecordingID    string       `json:"-"`
	RecordingURL   string       `json:"-"`
	HasRecording   bool         `json:"hasRecording"`
	ConsentAt      *time.Time   `json:"consentAt,omitempty"`
	CaptureEndAt   *time.Time   `json:"-"`
	ConnectedAt    *time.Time   `json:"connectedAt,omitempty"`
	EndedAt        *time.Time   `json:"endedAt,omitempty"`
	AssistAfter    *time.Time   `gorm:"index" json:"-"`
	CreatedAt      time.Time    `gorm:"index:idx_calls_workspace,priority:2,sort:desc" json:"createdAt"`
	UpdatedAt      time.Time    `json:"-"`
}

type TranscriptSegment struct {
	ID      string    `gorm:"primaryKey;size:255" json:"id"`
	CallID  string    `gorm:"not null;size:36;index:idx_transcript_call_when,priority:1" json:"-"`
	Call    Call      `gorm:"constraint:OnDelete:CASCADE;foreignKey:CallID" json:"-"`
	Speaker string    `json:"speaker"`
	Text    string    `json:"text"`
	HeardAt time.Time `gorm:"index:idx_transcript_call_when,priority:2" json:"heardAt"`
}

type FollowUp struct {
	ID         string    `gorm:"primaryKey;size:36" json:"id"`
	CallID     string    `gorm:"not null;size:36;index" json:"-"`
	Call       Call      `gorm:"constraint:OnDelete:CASCADE;foreignKey:CallID" json:"-"`
	ProviderID *string   `gorm:"uniqueIndex" json:"-"`
	Text       string    `json:"text"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}
