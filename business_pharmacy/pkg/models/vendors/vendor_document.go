package vendors

import (
	"time"

	"caravan/pkg/models/users"
	"gorm.io/gorm"
)

// VendorDocumentVerificationStatus represents the verification state of a vendor document.
type VendorDocumentVerificationStatus string

const (
	VendorDocumentPending   VendorDocumentVerificationStatus = "PENDING"
	VendorDocumentApproved  VendorDocumentVerificationStatus = "APPROVED"
	VendorDocumentRejected  VendorDocumentVerificationStatus = "REJECTED"
)

// VendorDocumentType represents the type of document uploaded for vendor verification.
type VendorDocumentType string

const (
	VendorDocumentBusinessLicense VendorDocumentType = "BUSINESS_LICENSE"
	VendorDocumentTaxCertificate  VendorDocumentType = "TAX_CERTIFICATE"
	VendorDocumentIDCard          VendorDocumentType = "ID_CARD"
	VendorDocumentAddressProof    VendorDocumentType = "ADDRESS_PROOF"
	VendorDocumentBankStatement   VendorDocumentType = "BANK_STATEMENT"
	VendorDocumentOther           VendorDocumentType = "OTHER"
)

// VendorDocument represents a document uploaded during vendor onboarding.
type VendorDocument struct {
	gorm.Model

	ApplicationID uint                       `json:"application_id" form:"application_id" gorm:"index;not null"`
	Application   *VendorApplication         `json:"application,omitempty" gorm:"foreignKey:ApplicationID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Type        VendorDocumentType           `json:"type" form:"type" gorm:"size:32;not null;index"`
	FileURL     string                       `json:"file_url" form:"file_url" gorm:"size:500;not null"`
	FileName    string                       `json:"file_name,omitempty" form:"file_name" gorm:"size:255"`
	MimeType    string                       `json:"mime_type,omitempty" form:"mime_type" gorm:"size:100"`
	SizeBytes   int64                        `json:"size_bytes,omitempty" form:"size_bytes"`

	VerificationStatus VendorDocumentVerificationStatus `json:"verification_status" form:"verification_status" gorm:"size:32;default:'PENDING';index;not null"`
	VerifiedBy         *uint                                `json:"verified_by,omitempty" gorm:"index"`
	VerifiedByAdmin    *users.Admin                         `json:"verified_by_admin,omitempty" gorm:"foreignKey:VerifiedBy;references:ID"`
	VerifiedAt         *time.Time                           `json:"verified_at,omitempty" form:"-"`
	RejectionReason    string                               `json:"rejection_reason,omitempty" form:"rejection_reason" gorm:"size:500"`
	AdminNote          string                               `json:"admin_note,omitempty" form:"-" gorm:"size:1000"`

	Metadata map[string]any `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (d *VendorDocument) BeforeCreate(tx *gorm.DB) error {
	if d.VerificationStatus == "" {
		d.VerificationStatus = VendorDocumentPending
	}
	return nil
}

// VendorDocumentCreateRequest is the payload for uploading a vendor document.
type VendorDocumentCreateRequest struct {
	ApplicationID uint               `json:"application_id" form:"application_id" binding:"required"`
	Type          VendorDocumentType `json:"type" form:"type" binding:"required"`
	FileURL       string             `json:"file_url" form:"file_url" binding:"required"`
	FileName      string             `json:"file_name,omitempty" form:"file_name"`
	MimeType      string             `json:"mime_type,omitempty" form:"mime_type"`
	SizeBytes     int64              `json:"size_bytes,omitempty" form:"size_bytes"`
}

// VendorDocumentVerifyRequest is the payload for admin verifying/rejecting a document.
type VendorDocumentVerifyRequest struct {
	Status VendorDocumentVerificationStatus `json:"status" binding:"required"` // APPROVED or REJECTED
	Note   string                           `json:"note,omitempty"`
}