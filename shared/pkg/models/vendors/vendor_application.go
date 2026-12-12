package vendors

import (
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// VendorApplicationStatus represents the onboarding/approval lifecycle of a vendor application.
type VendorApplicationStatus string

const (
	VendorApplicationPending     VendorApplicationStatus = "PENDING"      // Submitted, awaiting review
	VendorApplicationUnderReview VendorApplicationStatus = "UNDER_REVIEW" // Admin is reviewing documents
	VendorApplicationApproved    VendorApplicationStatus = "APPROVED"     // Approved, linked to active business account
	VendorApplicationRejected    VendorApplicationStatus = "REJECTED"     // Rejected by admin
	VendorApplicationCancelled   VendorApplicationStatus = "CANCELLED"    // Withdrawn by applicant
)

// VendorApplication is a seller/vendor onboarding application submitted before the
// business account is activated. Admin reviews documents and either approves
// (creating/activating the linked BusinessAccount) or rejects.
type VendorApplication struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Applicant identity
	BusinessName string `json:"business_name" form:"business_name" gorm:"size:255;not null;index"`
	TradeName    string `json:"trade_name,omitempty" form:"trade_name" gorm:"size:255"`
	Login        string `json:"login" form:"login" gorm:"size:100;uniqueIndex;not null"`
	Email        string `json:"email" form:"email" gorm:"size:255;index"`
	PrimaryPhone string `json:"primary_phone" form:"primary_phone" gorm:"size:32;not null"`

	// Business details
	BusinessCategoryID *uint                   `json:"business_category_id,omitempty" form:"business_category_id" gorm:"index"`
	BusinessCategory   *users.BusinessCategory `json:"business_category,omitempty" gorm:"foreignKey:BusinessCategoryID;references:ID"`
	BusinessTypeID     *uint                   `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType       *users.BusinessType     `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID"`
	TaxID              string                  `json:"tax_id,omitempty" form:"tax_id" gorm:"size:64"`
	RegistrationNumber string                  `json:"registration_number,omitempty" form:"registration_number" gorm:"size:64"`
	Description        string                  `json:"description,omitempty" form:"description" gorm:"type:text"`
	Address            string                  `json:"address,omitempty" form:"address" gorm:"size:500"`
	CityID             *uint                   `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	CountryID          *uint                   `json:"country_id,omitempty" form:"country_id" gorm:"index"`

	// Seller type & capabilities
	IsB2B          bool `json:"is_b2b" form:"is_b2b" gorm:"default:false"`
	IsLogistics    bool `json:"is_logistics" form:"is_logistics" gorm:"default:false"`
	AcceptsReturns bool `json:"accepts_returns" form:"accepts_returns" gorm:"default:true"`

	// Status & review
	Status          VendorApplicationStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	RejectionReason string                  `json:"rejection_reason,omitempty" form:"rejection_reason" gorm:"size:500"`
	ReviewedBy      *uint                   `json:"reviewed_by,omitempty" gorm:"index"`
	ReviewedByAdmin *users.Admin            `json:"reviewed_by_admin,omitempty" gorm:"foreignKey:ReviewedBy;references:ID"`
	ReviewedAt      *time.Time              `json:"reviewed_at,omitempty" form:"-"`
	AdminNote       string                  `json:"admin_note,omitempty" form:"-" gorm:"size:1000"`
	ApprovedAt      *time.Time              `json:"approved_at,omitempty" form:"-"`

	// Link to activated business account (populated after approval)
	BusinessID      *uint                  `json:"business_id,omitempty" form:"business_id" gorm:"index"`
	BusinessAccount *users.BusinessAccount `json:"business_account,omitempty" gorm:"foreignKey:BusinessID;references:ID"`

	// Documents uploaded during application (many-to-one)
	Documents []VendorDocument `json:"documents,omitempty" gorm:"foreignKey:ApplicationID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (a *VendorApplication) BeforeCreate(tx *gorm.DB) error {
	if a.Code == "" {
		a.Code = uuid.New().String()
	}
	if a.Status == "" {
		a.Status = VendorApplicationPending
	}
	return nil
}

// VendorApplicationPublic is a safe representation returned to applicants and public clients.
type VendorApplicationPublic struct {
	ID              uint                    `json:"id"`
	Code            string                  `json:"code"`
	BusinessName    string                  `json:"business_name"`
	TradeName       string                  `json:"trade_name"`
	Login           string                  `json:"login"`
	Email           string                  `json:"email"`
	PrimaryPhone    string                  `json:"primary_phone"`
	Status          VendorApplicationStatus `json:"status"`
	RejectionReason string                  `json:"rejection_reason,omitempty"`
	CreatedAt       string                  `json:"created_at"`
	ReviewedAt      string                  `json:"reviewed_at,omitempty"`
	ApprovedAt      string                  `json:"approved_at,omitempty"`
	BusinessID      *uint                   `json:"business_id,omitempty"`
}

// ToPublic converts the model to a public-safe representation.
func (a *VendorApplication) ToPublic() VendorApplicationPublic {
	return VendorApplicationPublic{
		ID:              a.ID,
		Code:            a.Code,
		BusinessName:    a.BusinessName,
		TradeName:       a.TradeName,
		Login:           a.Login,
		Email:           a.Email,
		PrimaryPhone:    a.PrimaryPhone,
		Status:          a.Status,
		RejectionReason: a.RejectionReason,
		CreatedAt:       a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		ReviewedAt:      optionalTime(a.ReviewedAt),
		ApprovedAt:      optionalTime(a.ApprovedAt),
		BusinessID:      a.BusinessID,
	}
}

func optionalTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}
