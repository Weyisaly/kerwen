package vendors

import (
	"caravan/pkg/models/feedback"
	"caravan/pkg/models/orders"
	"caravan/pkg/models/products"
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

// VendorReviewStats aggregates review metrics for a vendor.
type VendorReviewStats struct {
	TotalReviews    int64   `json:"total_reviews"`
	ApprovedReviews int64   `json:"approved_reviews"`
	AverageRating   float64 `json:"average_rating"`
}

// VendorReviewReplyRequest is the payload for replying to a customer review.
type VendorReviewReplyRequest struct {
	ReplyComment string `json:"reply_comment" form:"reply_comment" binding:"required"`
}

// Ensure DTOs reference existing packages to avoid unused import warnings in some builds.
var _ = products.Product{}
var _ = orders.Order{}
var _ = feedback.Review{}