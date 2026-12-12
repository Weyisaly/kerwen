package feedback

import (
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ReviewTargetType identifies what entity is being reviewed.
type ReviewTargetType string

const (
	TargetProduct  ReviewTargetType = "PRODUCT"  // Haryt barada syn / baha
	TargetBusiness ReviewTargetType = "BUSINESS" // Dükan / Restoran barada syn
	TargetDriver   ReviewTargetType = "DRIVER"   // Kuryer / Eltip beriji barada syn
	TargetOrder    ReviewTargetType = "ORDER"    // Sargyt tejribesi barada baha
)

// Review represents a rating and review written by a customer for a product, business, driver, or order.
type Review struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Target Entity classification
	TargetType ReviewTargetType `json:"target_type" form:"target_type" gorm:"size:32;not null;index"` // PRODUCT, BUSINESS, DRIVER, ORDER
	TargetID   uint             `json:"target_id" form:"target_id" gorm:"not null;index"`

	// Direct relational foreign keys (optional based on TargetType)
	ProductID  *uint                  `json:"product_id,omitempty" form:"product_id" gorm:"index"`
	Product    *products.Product      `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	BusinessID *uint                  `json:"business_id,omitempty" form:"business_id" gorm:"index"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	DriverID   *uint                  `json:"driver_id,omitempty" form:"driver_id" gorm:"index"`
	Driver     *users.DeliveryAgent   `json:"driver,omitempty" gorm:"foreignKey:DriverID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	OrderID    *uint                  `json:"order_id,omitempty" form:"order_id" gorm:"index"`
	Order      *orders.Order          `json:"order,omitempty" gorm:"foreignKey:OrderID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Author / Customer linkage
	CustomerID uint            `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Customer   *users.Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Ratings (1 to 5 stars)
	Rating         float64  `json:"rating" form:"rating" gorm:"type:decimal(2,1);not null;index"` // e.g. 5.0, 4.5
	QualityRating  *float64 `json:"quality_rating,omitempty" form:"quality_rating" gorm:"type:decimal(2,1)"`
	DeliveryRating *float64 `json:"delivery_rating,omitempty" form:"delivery_rating" gorm:"type:decimal(2,1)"`
	ServiceRating  *float64 `json:"service_rating,omitempty" form:"service_rating" gorm:"type:decimal(2,1)"`

	// Review content & Media
	Title    string                       `json:"title,omitempty" form:"title" gorm:"size:255"`
	Comment  string                       `json:"comment,omitempty" form:"comment" gorm:"type:text"`
	Pros     string                       `json:"pros,omitempty" form:"pros" gorm:"size:500"` // Gowy taraplary
	Cons     string                       `json:"cons,omitempty" form:"cons" gorm:"size:500"` // Ýetmezçilikleri
	Images   datatypes.JSONType[[]string] `json:"images,omitempty" gorm:"type:jsonb"`         // Müşderiniň çeken suratlary
	VideoURL string                       `json:"video_url,omitempty" form:"video_url" gorm:"size:500"`

	// Verification & Moderation status
	IsVerifiedPurchase bool `json:"is_verified_purchase" form:"is_verified_purchase" gorm:"default:true;index"` // Hakykatdan satyn alanmy
	IsApproved         bool `json:"is_approved" form:"is_approved" gorm:"default:true;index"`                   // Admin moderasiýasy
	IsAnonymous        bool `json:"is_anonymous" form:"is_anonymous" gorm:"default:false"`
	LikeCount          int  `json:"like_count" form:"like_count" gorm:"default:0"`
	DislikeCount       int  `json:"dislike_count" form:"dislike_count" gorm:"default:0"`

	// Business / Merchant Owner Reply & Admin Moderation
	ReplyComment        string     `json:"reply_comment,omitempty" form:"reply_comment" gorm:"type:text"`
	RepliedAt           *time.Time `json:"replied_at,omitempty" form:"replied_at"`
	RepliedByEmployeeID *uint      `json:"replied_by_employee_id,omitempty" form:"replied_by_employee_id"`
	AdminComment        string     `json:"admin_comment,omitempty" form:"admin_comment" gorm:"type:text"`
	IsHidden            bool       `json:"is_hidden" form:"is_hidden" gorm:"default:false;index"`
	ReportReason        string     `json:"report_reason,omitempty" form:"report_reason" gorm:"size:255"`
	ReportedAt          *time.Time `json:"reported_at,omitempty"`
}

func (r *Review) BeforeCreate(tx *gorm.DB) error {
	if r.Code == "" {
		r.Code = uuid.New().String()
	}
	return nil
}
