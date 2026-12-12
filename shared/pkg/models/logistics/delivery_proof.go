package logistics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProofType defines the type of delivery proof.
type ProofType string

const (
	ProofTypePickupPhoto    ProofType = "PICKUP_PHOTO"
	ProofTypeDropoffPhoto   ProofType = "DROPOFF_PHOTO"
	ProofTypeSignature      ProofType = "SIGNATURE"
	ProofTypeOTP            ProofType = "OTP"
	ProofTypeBarcode        ProofType = "BARCODE"
	ProofTypeQRCode         ProofType = "QR_CODE"
	ProofTypeCustomerSelfie ProofType = "CUSTOMER_SELFIE"
	ProofTypeIDCard         ProofType = "ID_CARD"
	ProofTypePackageLabel   ProofType = "PACKAGE_LABEL"
	ProofTypeDamagePhoto    ProofType = "DAMAGE_PHOTO"
	ProofTypeRefusalNote    ProofType = "REFUSAL_NOTE"
	ProofTypeCustom         ProofType = "CUSTOM"
)

// ProofCapturedBy defines who captured the proof.
type ProofCapturedBy string

const (
	ProofCapturedByDriver   ProofCapturedBy = "DRIVER"
	ProofCapturedByCustomer ProofCapturedBy = "CUSTOMER"
	ProofCapturedBySystem   ProofCapturedBy = "SYSTEM"
	ProofCapturedByAdmin    ProofCapturedBy = "ADMIN"
)

// DeliveryProof represents a proof of delivery/pickup.
type DeliveryProof struct {
	gorm.Model

	DeliveryCallID uint `json:"delivery_call_id" form:"delivery_call_id" gorm:"index;not null"`

	Type ProofType `json:"type" form:"type" gorm:"size:32;not null;index"`

	URL          string `json:"url" form:"url" gorm:"size:500;not null"` // S3/CDN URL
	ThumbnailURL string `json:"thumbnail_url,omitempty" form:"thumbnail_url" gorm:"size:500"`

	Latitude  float64 `json:"latitude" gorm:"type:decimal(10,8);not null"`
	Longitude float64 `json:"longitude" gorm:"type:decimal(11,8);not null"`
	Accuracy  float64 `json:"accuracy,omitempty" gorm:"type:decimal(8,2)"` // GPS accuracy in meters

	CapturedAt time.Time       `json:"captured_at" gorm:"not null;index"`
	CapturedBy ProofCapturedBy `json:"captured_by" gorm:"size:24;not null"`

	DeviceID   string `json:"device_id,omitempty" form:"device_id" gorm:"size:64"` // Mobile device ID
	AppVersion string `json:"app_version,omitempty" form:"app_version" gorm:"size:32"`

	Verified   bool       `json:"verified" gorm:"default:false;index"`
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	VerifiedBy *uint      `json:"verified_by,omitempty" gorm:"index"`

	// Proof-specific metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// For OTP proofs
	OTPCode      string     `json:"otp_code,omitempty" gorm:"size:10"`
	OTPExpiredAt *time.Time `json:"otp_expired_at,omitempty"`

	// For barcode/QR proofs
	BarcodeValue  string `json:"barcode_value,omitempty" gorm:"size:128"`
	BarcodeFormat string `json:"barcode_format,omitempty" gorm:"size:32"` // CODE128, QR_CODE, etc.

	// For signature proofs
	SignatureData string `json:"signature_data,omitempty" gorm:"type:text"` // Base64 encoded signature SVG/PNG
	SignerName    string `json:"signer_name,omitempty" gorm:"size:120"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	DeliveryCall *interface{} `json:"-" gorm:"foreignKey:DeliveryCallID;references:ID"`
}

// TableName returns the table name for the DeliveryProof model.
func (DeliveryProof) TableName() string {
	return "delivery_proofs"
}

// IsPhotoType checks if proof type is a photo.
func (p *DeliveryProof) IsPhotoType() bool {
	return p.Type == ProofTypePickupPhoto ||
		p.Type == ProofTypeDropoffPhoto ||
		p.Type == ProofTypeDamagePhoto ||
		p.Type == ProofTypePackageLabel ||
		p.Type == ProofTypeCustomerSelfie ||
		p.Type == ProofTypeIDCard
}

// IsVerificationType checks if proof type is a verification method.
func (p *DeliveryProof) IsVerificationType() bool {
	return p.Type == ProofTypeOTP ||
		p.Type == ProofTypeBarcode ||
		p.Type == ProofTypeQRCode ||
		p.Type == ProofTypeSignature
}

// IsOTPExpired checks if OTP proof is expired.
func (p *DeliveryProof) IsOTPExpired() bool {
	if p.Type != ProofTypeOTP || p.OTPExpiredAt == nil {
		return false
	}
	return time.Now().After(*p.OTPExpiredAt)
}

// GetOTPCode returns OTP code if proof is OTP type.
func (p *DeliveryProof) GetOTPCode() string {
	if p.Type == ProofTypeOTP {
		return p.OTPCode
	}
	return ""
}

// GetBarcodeValue returns barcode value if proof is barcode type.
func (p *DeliveryProof) GetBarcodeValue() string {
	if p.Type == ProofTypeBarcode || p.Type == ProofTypeQRCode {
		return p.BarcodeValue
	}
	return ""
}

// SetMetadata sets a metadata value.
func (p *DeliveryProof) SetMetadata(key string, value any) {
	data := p.Metadata.Data()
	if data == nil {
		data = make(map[string]any)
	}
	data[key] = value
	p.Metadata = datatypes.NewJSONType(data)
}

// GetMetadata gets a metadata value.
func (p *DeliveryProof) GetMetadata(key string) (any, bool) {
	data := p.Metadata.Data()
	if data == nil {
		return nil, false
	}
	val, ok := data[key]
	return val, ok
}
