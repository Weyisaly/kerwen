package feedback

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// FeedbackType defines the nature of the user feedback.
type FeedbackType string

const (
	TypeBugReport       FeedbackType = "BUG_REPORT"       // Programma ýalňyşlygy
	TypeFeatureRequest  FeedbackType = "FEATURE_REQUEST"  // Täze aýratynlyk teklibi
	TypeComplaint       FeedbackType = "COMPLAINT"        // Şikaýat
	TypeGeneralFeedback FeedbackType = "GENERAL_FEEDBACK" // Umumy pikir / Baha
	TypePraise          FeedbackType = "PRAISE"           // Minnetdarlyk
)

// FeedbackStatus represents administrative resolution status.
type FeedbackStatus string

const (
	StatusNew        FeedbackStatus = "NEW"
	StatusInReview   FeedbackStatus = "IN_REVIEW"
	StatusInProgress FeedbackStatus = "IN_PROGRESS"
	StatusResolved   FeedbackStatus = "RESOLVED"
	StatusRejected   FeedbackStatus = "REJECTED"
)

// PlatformFeedback stores user feedback, support requests, and bug reports about the app/platform.
type PlatformFeedback struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Submitter identity (optional if submitted anonymously or by guest)
	UserType string `json:"user_type" form:"user_type" gorm:"size:32;default:'CUSTOMER';index"` // CUSTOMER, BUSINESS, DRIVER, GUEST
	UserID   *uint  `json:"user_id,omitempty" form:"user_id" gorm:"index"`

	Name  string `json:"name,omitempty" form:"name" gorm:"size:120"`
	Phone string `json:"phone,omitempty" form:"phone" gorm:"size:32"`
	Email string `json:"email,omitempty" form:"email" gorm:"size:120"`

	// Feedback details
	Type        FeedbackType                 `json:"type" form:"type" gorm:"size:32;default:'GENERAL_FEEDBACK';not null;index"`
	Subject     string                       `json:"subject" form:"subject" gorm:"size:255;not null"`
	Message     string                       `json:"message" form:"message" gorm:"type:text;not null"`
	Rating      *int                         `json:"rating,omitempty" form:"rating"`          // Overall app satisfaction score (1-5)
	Attachments datatypes.JSONType[[]string] `json:"attachments,omitempty" gorm:"type:jsonb"` // Screenshots / crash logs

	// Device & Environment metadata (helpful for bug reproduction)
	DeviceMeta datatypes.JSONType[map[string]any] `json:"device_meta,omitempty" gorm:"type:jsonb"` // OS: Android 14, AppVersion: 2.1.0, Device: Samsung S24

	// Administrative resolution
	Status        FeedbackStatus `json:"status" form:"status" gorm:"size:32;default:'NEW';index;not null"`
	AdminNotes    string         `json:"admin_notes,omitempty" form:"admin_notes" gorm:"type:text"`
	AdminResponse string         `json:"admin_response,omitempty" form:"admin_response" gorm:"type:text"`
	ResolvedAt    *time.Time     `json:"resolved_at,omitempty" form:"resolved_at"`
}

func (f *PlatformFeedback) BeforeCreate(tx *gorm.DB) error {
	if f.Code == "" {
		f.Code = uuid.New().String()
	}
	return nil
}
