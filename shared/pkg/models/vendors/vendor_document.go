package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorDocumentType classifies the kind of KYC / verification document uploaded.
type VendorDocumentType string

const (
	VendorDocumentIDCard          VendorDocumentType = "ID_CARD"          // Government ID / passport
	VendorDocumentBusinessLicense VendorDocumentType = "BUSINESS_LICENSE" // Trade / business license
	VendorDocumentTaxCertificate  VendorDocumentType = "TAX_CERTIFICATE"  // Tax registration
	VendorDocumentBankStatement   VendorDocumentType = "BANK_STATEMENT"   // Bank account for payouts
	VendorDocumentCertificate     VendorDocumentType = "CERTIFICATE"      // Quality / conformity certificate
	VendorDocumentOther           VendorDocumentType = "OTHER"
)

// VendorDocumentVerificationStatus tracks admin verification of a document.
type VendorDocumentVerificationStatus string

const (
	VendorDocumentUnverified VendorDocumentVerificationStatus = "UNVERIFIED"
	VendorDocumentPending    VendorDocumentVerificationStatus = "PENDING"
	VendorDocumentApproved   VendorDocumentVerificationStatus = "APPROVED"
	VendorDocumentRejected   VendorDocumentVerificationStatus = "REJECTED"
)

// VendorDocument is an uploaded KYC / verification document attached to a vendor application.
type VendorDocument struct {
	gorm.Model

	Code          string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	ApplicationID uint   `json:"application_id" form:"application_id" gorm:"index;not null"`

	// Document classification
	DocumentType VendorDocumentType `json:"document_type" form:"document_type" gorm:"size:32;not null;index"`
	Type         VendorDocumentType `json:"-" form:"-" gorm:"-"`
	Label        string             `json:"label,omitempty" form:"label" gorm:"size:128"` // Human readable label e.g. "Passport"

	// File storage
	FileURL   string `json:"file_url" form:"file_url" gorm:"size:500;not null"` // Public /uploads URL
	FileName  string `json:"file_name,omitempty" form:"file_name" gorm:"size:255"`
	FileSize  int64  `json:"file_size,omitempty" form:"file_size" gorm:"default:0"`
	SizeBytes int64  `json:"-" form:"-" gorm:"-"`
	MimeType  string `json:"mime_type,omitempty" form:"mime_type" gorm:"size:128"`

	// Verification lifecycle
	Status             VendorDocumentVerificationStatus `json:"status" form:"status" gorm:"size:32;default:'UNVERIFIED';index;not null"`
	VerificationStatus VendorDocumentVerificationStatus `json:"-" form:"-" gorm:"-"`
	VerifiedBy         *uint                            `json:"verified_by,omitempty" gorm:"index"` // admin user id
	VerifiedAt         *time.Time                       `json:"verified_at,omitempty" form:"-"`
	VerificationNote   string                           `json:"verification_note,omitempty" form:"-" gorm:"size:500"`
	RejectionReason    string                           `json:"rejection_reason,omitempty" form:"-" gorm:"size:500"`
}

func (d *VendorDocument) BeforeCreate(tx *gorm.DB) error {
	if d.Code == "" {
		d.Code = uuid.New().String()
	}
	if d.Status == "" {
		d.Status = VendorDocumentUnverified
	}
	return nil
}
