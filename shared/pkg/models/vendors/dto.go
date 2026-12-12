package vendors

import (
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"time"
)

// ---------------------------------------------------------------
// Request DTOs
// ---------------------------------------------------------------

// VendorApplicationCreateRequest is the payload for submitting a vendor application.
type VendorApplicationCreateRequest struct {
	BusinessName       string `json:"business_name" form:"business_name" binding:"required"`
	TradeName          string `json:"trade_name,omitempty" form:"trade_name"`
	Login              string `json:"login" form:"login" binding:"required"`
	Email              string `json:"email" form:"email"`
	PrimaryPhone       string `json:"primary_phone" form:"primary_phone" binding:"required"`
	BusinessCategoryID *uint  `json:"business_category_id,omitempty" form:"business_category_id"`
	BusinessTypeID     *uint  `json:"business_type_id,omitempty" form:"business_type_id"`
	TaxID              string `json:"tax_id,omitempty" form:"tax_id"`
	RegistrationNumber string `json:"registration_number,omitempty" form:"registration_number"`
	Description        string `json:"description,omitempty" form:"description"`
	Address            string `json:"address,omitempty" form:"address"`
	CityID             *uint  `json:"city_id,omitempty" form:"city_id"`
	CountryID          *uint  `json:"country_id,omitempty" form:"country_id"`
	IsB2B              bool   `json:"is_b2b" form:"is_b2b"`
	IsLogistics        bool   `json:"is_logistics" form:"is_logistics"`
	AcceptsReturns     bool   `json:"accepts_returns" form:"accepts_returns"`
}

// VendorApplicationReviewRequest is the payload for admin approving/rejecting an application.
type VendorApplicationReviewRequest struct {
	Status          VendorApplicationStatus `json:"status" binding:"required"` // APPROVED or REJECTED
	RejectionReason string                  `json:"rejection_reason,omitempty"`
	AdminNote       string                  `json:"admin_note,omitempty"`
}

// VendorDocumentVerifyRequest is the payload for admin verifying/rejecting a document.
type VendorDocumentVerifyRequest struct {
	Status VendorDocumentVerificationStatus `json:"status" binding:"required"` // APPROVED or REJECTED
	Note   string                           `json:"note,omitempty"`
}

// VendorSettingsUpdateRequest is the payload for updating vendor settings.
type VendorSettingsUpdateRequest struct {
	ShopTitle          string   `json:"shop_title,omitempty" form:"shop_title"`
	ShopDescription    string   `json:"shop_description,omitempty" form:"shop_description"`
	ShopPolicy         string   `json:"shop_policy,omitempty" form:"shop_policy"`
	AcceptsOrders      *bool    `json:"accepts_orders,omitempty" form:"accepts_orders"`
	VacationMode       *bool    `json:"vacation_mode,omitempty" form:"vacation_mode"`
	VacationMessage    string   `json:"vacation_message,omitempty" form:"vacation_message"`
	AutoAcceptOrders   *bool    `json:"auto_accept_orders,omitempty" form:"auto_accept_orders"`
	AllowCOD           *bool    `json:"allow_cod,omitempty" form:"allow_cod"`
	AllowOnlinePayment *bool    `json:"allow_online_payment,omitempty" form:"allow_online_payment"`
	CommissionPercent  *float64 `json:"commission_percent,omitempty" form:"commission_percent"`
	PayoutThreshold    *float64 `json:"payout_threshold,omitempty" form:"payout_threshold"`
	PayoutPeriodDays   *int     `json:"payout_period_days,omitempty" form:"payout_period_days"`
	EmailNotifications *bool    `json:"email_notifications,omitempty" form:"email_notifications"`
	PushNotifications  *bool    `json:"push_notifications,omitempty" form:"push_notifications"`
	SMSNotifications   *bool    `json:"sms_notifications,omitempty" form:"sms_notifications"`
	NotifyNewOrder     *bool    `json:"notify_new_order,omitempty" form:"notify_new_order"`
	NotifyLowStock     *bool    `json:"notify_low_stock,omitempty" form:"notify_low_stock"`
	NotifyNewReview    *bool    `json:"notify_new_review,omitempty" form:"notify_new_review"`
}

// VendorPayoutCreateRequest is the payload for requesting a payout.
type VendorPayoutCreateRequest struct {
	RequestedAmount float64            `json:"requested_amount" form:"requested_amount" binding:"required,gt=0"`
	FeeAmount       float64            `json:"fee_amount,omitempty" form:"fee_amount"`
	Method          VendorPayoutMethod `json:"method" form:"method" binding:"required"`
	AccountTitle    string             `json:"account_title,omitempty" form:"account_title"`
	AccountNumber   string             `json:"account_number,omitempty" form:"account_number"`
	BankName        string             `json:"bank_name,omitempty" form:"bank_name"`
	Branch          string             `json:"branch,omitempty" form:"branch"`
	SWIFT           string             `json:"swift,omitempty" form:"swift"`
	IBAN            string             `json:"iban,omitempty" form:"iban"`
	WalletID        string             `json:"wallet_id,omitempty" form:"wallet_id"`
	PhoneNumber     string             `json:"phone_number,omitempty" form:"phone_number"`
}

// VendorPayoutProcessRequest is the payload for admin processing a payout.
type VendorPayoutProcessRequest struct {
	Status        VendorPayoutStatus `json:"status" binding:"required"` // APPROVED, PROCESSING, COMPLETED, FAILED, CANCELLED
	FailureReason string             `json:"failure_reason,omitempty"`
	AdminNote     string             `json:"admin_note,omitempty"`
	Reference     string             `json:"reference,omitempty"`
}

// VendorCouponCreateRequest is the payload for creating a vendor coupon.
type VendorCouponCreateRequest struct {
	CouponCode           string           `json:"coupon_code" form:"coupon_code" binding:"required"`
	Name                 string           `json:"name" form:"name" binding:"required"`
	Description          string           `json:"description,omitempty" form:"description"`
	Type                 VendorCouponType `json:"type" form:"type" binding:"required"`
	Value                float64          `json:"value" form:"value" binding:"required,gt=0"`
	MaxDiscountAmount    *float64         `json:"max_discount_amount,omitempty" form:"max_discount_amount"`
	MinOrderAmount       float64          `json:"min_order_amount" form:"min_order_amount"`
	AppliesToAllProducts bool             `json:"applies_to_all_products" form:"applies_to_all_products"`
	ProductIDs           []uint           `json:"product_ids,omitempty" form:"product_ids"`
	CategoryIDs          []uint           `json:"category_ids,omitempty" form:"category_ids"`
	IsB2BOnly            bool             `json:"is_b2b_only" form:"is_b2b_only"`
	NewCustomersOnly     bool             `json:"new_customers_only" form:"new_customers_only"`
	UsageLimit           int              `json:"usage_limit" form:"usage_limit"`
	UsageLimitPerUser    int              `json:"usage_limit_per_user" form:"usage_limit_per_user"`
	StartsAt             *time.Time       `json:"starts_at,omitempty" form:"starts_at"`
	ExpiresAt            *time.Time       `json:"expires_at,omitempty" form:"expires_at"`
}

// VendorCouponUpdateRequest is the payload for updating a vendor coupon.
type VendorCouponUpdateRequest struct {
	Name                 *string             `json:"name,omitempty" form:"name"`
	Description          *string             `json:"description,omitempty" form:"description"`
	Type                 *VendorCouponType   `json:"type,omitempty" form:"type"`
	Value                *float64            `json:"value,omitempty" form:"value"`
	MaxDiscountAmount    *float64            `json:"max_discount_amount,omitempty" form:"max_discount_amount"`
	MinOrderAmount       *float64            `json:"min_order_amount,omitempty" form:"min_order_amount"`
	AppliesToAllProducts *bool               `json:"applies_to_all_products,omitempty" form:"applies_to_all_products"`
	ProductIDs           []uint              `json:"product_ids,omitempty" form:"product_ids"`
	CategoryIDs          []uint              `json:"category_ids,omitempty" form:"category_ids"`
	IsB2BOnly            *bool               `json:"is_b2b_only,omitempty" form:"is_b2b_only"`
	NewCustomersOnly     *bool               `json:"new_customers_only,omitempty" form:"new_customers_only"`
	UsageLimit           *int                `json:"usage_limit,omitempty" form:"usage_limit"`
	UsageLimitPerUser    *int                `json:"usage_limit_per_user,omitempty" form:"usage_limit_per_user"`
	Status               *VendorCouponStatus `json:"status,omitempty" form:"status"`
	StartsAt             *time.Time          `json:"starts_at,omitempty" form:"starts_at"`
	ExpiresAt            *time.Time          `json:"expires_at,omitempty" form:"expires_at"`
}

// VendorReviewReplyRequest is the payload for replying to a customer review.
type VendorReviewReplyRequest struct {
	ReplyComment string `json:"reply_comment" form:"reply_comment" binding:"required"`
}

// VendorOrderStatusUpdateRequest is the payload for updating a vendor order's status.
type VendorOrderStatusUpdateRequest struct {
	Status            orders.OrderStatus `json:"status" binding:"required"`
	CourierProofPhoto string             `json:"courier_proof_photo,omitempty" form:"courier_proof_photo"`
	TrackingNumber    string             `json:"tracking_number,omitempty" form:"tracking_number"`
	CourierCompany    string             `json:"courier_company,omitempty" form:"courier_company"`
	CancelReason      string             `json:"cancel_reason,omitempty" form:"cancel_reason"`
	InternalNotes     string             `json:"internal_notes,omitempty" form:"internal_notes"`
}

// VendorStockAdjustmentRequest is the payload for adjusting product/variant stock.
type VendorStockAdjustmentRequest struct {
	ProductID     uint    `json:"product_id" form:"product_id" binding:"required"`
	VariantID     *uint   `json:"variant_id,omitempty" form:"variant_id"`
	StockQuantity float64 `json:"stock_quantity" form:"stock_quantity" binding:"required,gte=0"`
	Reason        string  `json:"reason" form:"reason" binding:"required"` // RESTOCK, SALE, DAMAGE, CORRECTION
	ReferenceID   *uint   `json:"reference_id,omitempty" form:"reference_id"`
	ReferenceType string  `json:"reference_type,omitempty" form:"reference_type"` // ORDER, PURCHASE, ADJUSTMENT
}

// VendorStaffRoleCreateRequest is the payload for creating a staff role.
type VendorStaffRoleCreateRequest struct {
	Name        string   `json:"name" form:"name" binding:"required"`
	Description string   `json:"description,omitempty" form:"description"`
	Permissions []string `json:"permissions" form:"permissions"`
	IsActive    *bool    `json:"is_active,omitempty" form:"is_active"`
}

// ---------------------------------------------------------------
// Response DTOs
// ---------------------------------------------------------------

// VendorDashboardStats is the analytics snapshot for the vendor dashboard.
type VendorDashboardStats struct {
	TotalOrders      int64   `json:"total_orders"`
	PendingOrders    int64   `json:"pending_orders"`
	CompletedOrders  int64   `json:"completed_orders"`
	CancelledOrders  int64   `json:"cancelled_orders"`
	TotalRevenue     float64 `json:"total_revenue"`
	TotalCommission  float64 `json:"total_commission"`
	NetEarnings      float64 `json:"net_earnings"`
	AvailableBalance float64 `json:"available_balance"`
	TotalProducts    int64   `json:"total_products"`
	ActiveProducts   int64   `json:"active_products"`
	LowStockProducts int64   `json:"low_stock_products"`
	TotalReviews     int64   `json:"total_reviews"`
	AverageRating    float64 `json:"average_rating"`
	OrdersToday      int64   `json:"orders_today"`
	RevenueToday     float64 `json:"revenue_today"`
}

// VendorOrderSummary is a compact order representation for vendor lists.
type VendorOrderSummary struct {
	ID            uint                 `json:"id"`
	Code          string               `json:"code"`
	OrderNumber   string               `json:"order_number"`
	CustomerName  string               `json:"customer_name"`
	CustomerPhone string               `json:"customer_phone"`
	Status        orders.OrderStatus   `json:"status"`
	PaymentStatus orders.PaymentStatus `json:"payment_status"`
	OrderType     orders.OrderType     `json:"order_type"`
	TotalAmount   float64              `json:"total_amount"`
	CurrencyCode  string               `json:"currency_code"`
	ItemCount     int                  `json:"item_count"`
	CreatedAt     string               `json:"created_at"`
	DeliveredAt   string               `json:"delivered_at,omitempty"`
}

// VendorEarningSummary aggregates earnings by status.
type VendorEarningSummary struct {
	PendingAmount   float64 `json:"pending_amount"`
	PayableAmount   float64 `json:"payable_amount"`
	PaidAmount      float64 `json:"paid_amount"`
	TotalEarned     float64 `json:"total_earned"`
	TotalCommission float64 `json:"total_commission"`
}

// VendorReviewWithProduct is a review with product context for the vendor.
type VendorReviewWithProduct struct {
	ID           uint             `json:"id"`
	Code         string           `json:"code"`
	CustomerName string           `json:"customer_name"`
	Rating       float64          `json:"rating"`
	Title        string           `json:"title"`
	Comment      string           `json:"comment"`
	IsVerified   bool             `json:"is_verified"`
	IsApproved   bool             `json:"is_approved"`
	ReplyComment string           `json:"reply_comment,omitempty"`
	RepliedAt    string           `json:"replied_at,omitempty"`
	ProductID    uint             `json:"product_id"`
	ProductName  string           `json:"product_name"`
	ProductSlug  string           `json:"product_slug"`
	CreatedAt    string           `json:"created_at"`
	Review       *feedback.Review `json:"-"` // internal, not exposed directly
}

// CouponUsage is a redemption record summary.
type CouponUsage struct {
	CouponCode string  `json:"coupon_code"`
	Uses       int     `json:"uses"`
	Limit      int     `json:"limit"`
	Discount   float64 `json:"discount"`
}

// VendorReviewStats aggregates review metrics for a vendor.
type VendorReviewStats struct {
	TotalReviews    int     `json:"total_reviews"`
	ApprovedReviews int     `json:"approved_reviews"`
	AverageRating   float64 `json:"average_rating"`
}

// Ensure DTOs reference existing packages to avoid unused import warnings in some builds.
var _ = products.Product{}
var _ = orders.Order{}
var _ = feedback.Review{}
