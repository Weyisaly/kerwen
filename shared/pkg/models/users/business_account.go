package users

import (
	"caravan/shared/pkg/models/location"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BusinessStatus represents the lifecycle and approval state of a business account.
type BusinessStatus string

const (
	BusinessStatusPendingApproval BusinessStatus = "PENDING_APPROVAL" // Waiting for admin confirmation
	BusinessStatusActive          BusinessStatus = "ACTIVE"           // Verified and operational
	BusinessStatusSuspended       BusinessStatus = "SUSPENDED"        // Temporarily paused by admin or merchant
	BusinessStatusBlocked         BusinessStatus = "BLOCKED"          // Blocked by platform admin
	BusinessStatusInactive        BusinessStatus = "INACTIVE"         // Inactive / closed
	BusinessStatusPendingPayment  BusinessStatus = "PENDING_PAYMENT"  // Awaiting subscription or setup payment
	BusinessStatusRejected        BusinessStatus = "REJECTED"         // Registration rejected by admin

	// Common lifecycle aliases (matching Order/Subscription convention)
	StatusBusinessPendingApproval = BusinessStatusPendingApproval
	StatusBusinessActive          = BusinessStatusActive
	StatusBusinessSuspended       = BusinessStatusSuspended
	StatusBusinessBlocked         = BusinessStatusBlocked
	StatusBusinessInactive        = BusinessStatusInactive
	StatusBusinessPendingPayment  = BusinessStatusPendingPayment
	StatusBusinessRejected        = BusinessStatusRejected
)

type BusinessAccount struct {
	gorm.Model
	Code string `json:"code" form:"code" gorm:"uniqueIndex;size:36"`

	// Primary Category (optional single main category)
	BusinessCategoryID *uint             `json:"business_category_id,omitempty" form:"business_category_id" gorm:"index"`
	BusinessCategory   *BusinessCategory `json:"business_category,omitempty" gorm:"foreignKey:BusinessCategoryID;references:ID"`
	BusinessTypeID     *uint             `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType       *BusinessType     `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID"`

	// Multiple Categories (Many-to-Many list of categories)
	Categories []BusinessCategory `json:"categories,omitempty" gorm:"many2many:business_account_categories;"`

	Login              string         `json:"login" form:"login" gorm:"uniqueIndex:idx_business_accounts_login,where:deleted_at IS NULL;not null"`
	Password           string         `json:"-" form:"password"`
	UserRole           string         `json:"user_role" form:"user_role" gorm:"default:'business'"`
	Name               string         `json:"name" form:"name"`
	Description        string         `json:"description" form:"description"`
	Logo               string         `json:"logo" form:"logo"`
	Banner             string         `json:"banner" form:"banner"`
	PrimaryPhoneNumber string         `json:"primary_phone_number" form:"primary_phone_number"`
	Delivery           bool           `json:"delivery_agent" form:"delivery_agent"`
	IsVerified         bool           `json:"is_verified" form:"is_verified"`
	Status             BusinessStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING_APPROVAL';index;not null"`
	Rating             float64        `json:"rating" form:"rating"`
	ReviewCount        int            `json:"review_count" form:"review_count"`
	ExpireDate         time.Time      `json:"expire_date" form:"expire_date"`
	Longitude          float64        `json:"longitude" form:"longitude"`
	Latitude           float64        `json:"latitude" form:"latitude"`

	PhoneNumber datatypes.JSONType[[]string] `json:"phone_number" gorm:"type:jsonb"`
	Email       string                       `json:"email" form:"email"`
	Address     string                       `json:"address" form:"address" gorm:"size:500"`
	CityID      *uint                        `json:"city_id" form:"city_id" gorm:"index"`
	City        *location.City               `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID"`
	StateID     *uint                        `json:"state_id" form:"state_id" gorm:"index"`
	State       *location.State              `json:"state,omitempty" gorm:"foreignKey:StateID;references:ID"`
	CountryID   *uint                        `json:"country_id" form:"country_id" gorm:"index"`
	Country     *location.Country            `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID"`
	DistrictID  *uint                        `json:"district_id" form:"district_id" gorm:"index"`
	District    *location.District           `json:"district,omitempty" gorm:"foreignKey:DistrictID;references:ID"`
	LocationID  *uint                        `json:"location_id" form:"location_id" gorm:"index"`
	Location    *location.Location           `json:"location,omitempty" gorm:"foreignKey:LocationID;references:ID"`
	// MembershipID is the subscription_plans.id this business belongs to. It has
	// no typed GORM relation because the subscriptions package imports users,
	// which would create an import cycle. BusinessSubscription carries the
	// billing lifecycle (status, dates, invoices) for this same plan.
	MembershipID          *uint                      `json:"membership_id,omitempty" form:"membership_id" gorm:"index"`
	PushToken             string                     `json:"push_token" form:"push_token"`
	ClosedAt              *time.Time                 `json:"closed_at,omitempty"`
	PreferredLogisticsIDs datatypes.JSONType[[]uint] `json:"preferred_logistics_ids,omitempty" gorm:"type:jsonb"`
	// B2B & Wholesale Trading Capabilities
	B2B                  bool    `json:"b2b" form:"b2b" gorm:"default:false;index"`                                               // true = Wholesale Seller & Buyer, false = Buyer only
	B2BCreditLimit       float64 `json:"b2b_credit_limit" form:"b2b_credit_limit" gorm:"type:decimal(16,2);default:0.00"`         // Her bir beýleki biznes hasap üçin berilýän aýratyn özbaşdak kredit çägi (Individual per-business credit limit, e.g. 80,000 TMT per account)
	B2BAvailableCredit   float64 `json:"b2b_available_credit" form:"b2b_available_credit" gorm:"type:decimal(16,2);default:0.00"` // Galan elýeterli kredit çägi
	B2BMaxCreditTermDays int     `json:"b2b_max_credit_term_days" form:"b2b_max_credit_term_days" gorm:"default:30"`              // Maksimal kredit töleg möhleti (gün)
	B2BMinOrderAmount    float64 `json:"b2b_min_order_amount" form:"b2b_min_order_amount" gorm:"type:decimal(12,2);default:0.00"` // Iň pes lomaý sargyt mukdary

	// Store Availability & Operating Schedule
	IsOpen       bool                               `json:"is_open" form:"is_open" gorm:"default:true;index"`
	IsBusy       bool                               `json:"is_busy" form:"is_busy" gorm:"default:false"`
	WorkingHours datatypes.JSONType[map[string]any] `json:"working_hours,omitempty" gorm:"type:jsonb"`

	// Logistics Provider (Aýratyn Logistika / Eltip bermek kompaniýasy)
	IsLogistics        bool `json:"is_logistics" form:"is_logistics" gorm:"default:false;index"`              // true = Logistics / Delivery Service Business
	LogisticsAvailable bool `json:"logistics_available" form:"logistics_available" gorm:"default:true;index"` // Is ready to accept delivery_agent orders
	LogisticsFleetSize int  `json:"logistics_fleet_size" form:"logistics_fleet_size" gorm:"default:0"`        // Number of couriers / vehicles in fleet

	// API Keys
	APIKeys []APIKey `json:"api_keys,omitempty" gorm:"foreignKey:BusinessID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Physical Branches & Staff Members
	Branches  []BusinessBranch   `json:"branches,omitempty" gorm:"foreignKey:BusinessID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	Employees []BusinessEmployee `json:"employees,omitempty" gorm:"foreignKey:BusinessID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (c *BusinessAccount) BeforeCreate(tx *gorm.DB) error {
	if c.Code == "" {
		c.Code = uuid.New().String()
	}
	if c.Status == "" {
		c.Status = BusinessStatusPendingApproval
	}
	return nil
}

// IsActiveStatus returns true if the business has an active status.
func (c *BusinessAccount) IsActiveStatus() bool {
	return c.Status == BusinessStatusActive
}

// IsPendingApproval returns true if the business is waiting for admin approval.
func (c *BusinessAccount) IsPendingApproval() bool {
	return c.Status == BusinessStatusPendingApproval
}

// CategoryNames returns a slice of all associated category names.
func (c *BusinessAccount) CategoryNames() []string {
	var names []string
	if c.BusinessCategory != nil && c.BusinessCategory.Name != "" {
		names = append(names, c.BusinessCategory.Name)
	}
	for _, cat := range c.Categories {
		if cat.Name != "" && (c.BusinessCategory == nil || cat.ID != c.BusinessCategory.ID) {
			names = append(names, cat.Name)
		}
	}
	return names
}

type BusinessAccountAdminListResponse struct {
	Name                 string         `json:"name"`
	Login                string         `json:"login"`
	Code                 string         `json:"code"`
	Logo                 string         `json:"logo"`
	Description          string         `json:"description"`
	Rating               float64        `json:"rating"`
	ReviewCount          int            `json:"review_count"`
	Status               BusinessStatus `json:"status"`
	IsVerified           bool           `json:"is_verified"`
	Delivery             bool           `json:"delivery_agent"`
	B2B                  bool           `json:"b2b"`
	Address              string         `json:"address"`
	BusinessCategoryName string         `json:"business_category_name"`
	Categories           []string       `json:"categories,omitempty"`
}

func (c *BusinessAccount) ToAdminListItemResponse() BusinessAccountAdminListResponse {
	categoryName := ""
	if c.BusinessCategory != nil {
		categoryName = c.BusinessCategory.Name
	}
	return BusinessAccountAdminListResponse{
		Name:                 c.Name,
		Login:                c.Login,
		Code:                 c.Code,
		Logo:                 c.Logo,
		Description:          c.Description,
		Rating:               c.Rating,
		ReviewCount:          c.ReviewCount,
		Status:               c.Status,
		IsVerified:           c.IsVerified,
		Delivery:             c.Delivery,
		B2B:                  c.B2B,
		Address:              c.Address,
		BusinessCategoryName: categoryName,
		Categories:           c.CategoryNames(),
	}
}

type BusinessAccountListResponse struct {
	ID                   uint           `json:"id"`
	Name                 string         `json:"name"`
	Code                 string         `json:"code"`
	Logo                 string         `json:"logo"`
	Banner               string         `json:"banner"`
	Description          string         `json:"description"`
	Rating               float64        `json:"rating"`
	ReviewCount          int            `json:"review_count"`
	Status               BusinessStatus `json:"status"`
	IsVerified           bool           `json:"is_verified"`
	Delivery             bool           `json:"delivery_agent"`
	B2B                  bool           `json:"b2b"`
	Address              string         `json:"address"`
	BusinessCategoryName string         `json:"business_category_name"`
	Categories           []string       `json:"categories,omitempty"`
}

type BusinessAccountPublicDetailResponse struct {
	ID                   uint               `json:"id"`
	Name                 string             `json:"name"`
	Code                 string             `json:"code"`
	Logo                 string             `json:"logo"`
	Banner               string             `json:"banner"`
	Description          string             `json:"description"`
	Rating               float64            `json:"rating"`
	ReviewCount          int                `json:"review_count"`
	Status               BusinessStatus     `json:"status"`
	IsVerified           bool               `json:"is_verified"`
	Delivery             bool               `json:"delivery_agent"`
	B2B                  bool               `json:"b2b"`
	Address              string             `json:"address"`
	BusinessCategoryName string             `json:"business_category_name"`
	Categories           []BusinessCategory `json:"categories,omitempty"`
	Latitude             float64            `json:"latitude"`
	Longitude            float64            `json:"longitude"`
	PrimaryPhone         string             `json:"primary_phone_number"`
	WebSite              string             `json:"web_site"`
}

func (c *BusinessAccount) ToPublicDetailResponse() BusinessAccountPublicDetailResponse {
	categoryName := ""
	if c.BusinessCategory != nil {
		categoryName = c.BusinessCategory.Name
	}
	return BusinessAccountPublicDetailResponse{
		ID:                   c.ID,
		Name:                 c.Name,
		Code:                 c.Code,
		Logo:                 c.Logo,
		Banner:               c.Banner,
		Description:          c.Description,
		Rating:               c.Rating,
		ReviewCount:          c.ReviewCount,
		Status:               c.Status,
		IsVerified:           c.IsVerified,
		Delivery:             c.Delivery,
		B2B:                  c.B2B,
		Address:              c.Address,
		BusinessCategoryName: categoryName,
		Categories:           c.Categories,
		Latitude:             c.Latitude,
		Longitude:            c.Longitude,
		PrimaryPhone:         c.PrimaryPhoneNumber,
	}
}

func (c *BusinessAccount) ToListItemResponse() BusinessAccountListResponse {
	categoryName := ""
	if c.BusinessCategory != nil {
		categoryName = c.BusinessCategory.Name
	}
	return BusinessAccountListResponse{
		ID:                   c.ID,
		Name:                 c.Name,
		Code:                 c.Code,
		Logo:                 c.Logo,
		Banner:               c.Banner,
		Description:          c.Description,
		Rating:               c.Rating,
		ReviewCount:          c.ReviewCount,
		Status:               c.Status,
		IsVerified:           c.IsVerified,
		Delivery:             c.Delivery,
		B2B:                  c.B2B,
		Address:              c.Address,
		BusinessCategoryName: categoryName,
		Categories:           c.CategoryNames(),
	}
}
