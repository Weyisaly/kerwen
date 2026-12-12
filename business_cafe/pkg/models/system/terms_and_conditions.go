package system

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TermsAudience defines which user realm a Terms & Conditions document applies to.
type TermsAudience string

const (
	TermsAudienceCustomer TermsAudience = "CUSTOMER"
	TermsAudienceBusiness TermsAudience = "BUSINESS"
	TermsAudienceDelivery TermsAudience = "DELIVERY"
)

// TermsAndCondition stores versioned HTML Terms & Conditions documents for
// customers, businesses, or delivery_agent agents.
type TermsAndCondition struct {
	gorm.Model

	Code        string        `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	Audience    TermsAudience `json:"audience" form:"audience" gorm:"size:24;index;not null"` // CUSTOMER, BUSINESS, DELIVERY
	Title       string        `json:"title" form:"title" gorm:"size:200;not null"`
	Version     string        `json:"version" form:"version" gorm:"size:32;default:'1.0';not null"`
	Language    string        `json:"language" form:"language" gorm:"size:12;default:'tk';index"`
	FileURL     string        `json:"file_url,omitempty" form:"file_url" gorm:"size:500"`
	FileName    string        `json:"file_name,omitempty" form:"file_name" gorm:"size:255"`
	ContentHTML string        `json:"content_html,omitempty" form:"content_html" gorm:"type:text"`
	IsActive    bool          `json:"is_active" form:"is_active" gorm:"default:true;index"`
	PublishedAt *time.Time    `json:"published_at,omitempty" gorm:"index"`
	Notes       string        `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	CreatedByAdminID *uint `json:"created_by_admin_id,omitempty" gorm:"index"`
	UpdatedByAdminID *uint `json:"updated_by_admin_id,omitempty" gorm:"index"`
}

func (t *TermsAndCondition) BeforeCreate(tx *gorm.DB) error {
	if t.Code == "" {
		t.Code = uuid.New().String()
	}
	if t.Version == "" {
		t.Version = "1.0"
	}
	if t.Language == "" {
		t.Language = "tk"
	}
	return nil
}
