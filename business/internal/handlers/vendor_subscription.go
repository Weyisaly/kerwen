package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Subscription & Billing (read/write for the authenticated vendor)
// ---------------------------------------------------------------

// VendorSubscriptionGet returns the authenticated vendor's active subscription
// with plan details and recent invoices.
func VendorSubscriptionGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub subscriptions.BusinessSubscription
	if err := database.DB.
		Preload("Plan").
		Preload("Invoices").
		Where("business_id = ?", businessID).
		Order("created_at DESC").
		First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription not found"})
		return
	}

	var settings vendors.VendorSettings
	_ = database.DB.Where("business_id = ?", businessID).First(&settings)

	now := time.Now().UTC()
	c.JSON(http.StatusOK, gin.H{
		"data":               sub,
		"settings":           settings,
		"is_active":          sub.IsCurrentlyActive(now),
		"days_remaining":     sub.DaysRemaining(now),
		"commission_percent": settings.CommissionPercent,
		"payout_threshold":   settings.PayoutThreshold,
		"payout_period_days": settings.PayoutPeriodDays,
	})
}

// VendorSubscriptionPlans lists available subscription plans a vendor can join.
func VendorSubscriptionPlans(c *gin.Context) {
	q := database.DB.Model(&subscriptions.SubscriptionPlan{}).Where("is_active = ?", true)

	// Filter by business_type_id
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		q = q.Where("business_type_id = ?", businessTypeID)
	}

	utils.RespondPaginated[subscriptions.SubscriptionPlan](c, q, "name", "price", "sort_order")
}

// VendorSubscriptionRequest creates a subscription request for the vendor.
// Status starts as PENDING_APPROVAL awaiting admin confirmation.
func VendorSubscriptionRequest(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type req struct {
		PlanID           uint   `json:"plan_id" form:"plan_id" binding:"required"`
		PaymentMethod    string `json:"payment_method" form:"payment_method"`
		PaymentReference string `json:"payment_reference,omitempty" form:"payment_reference"`
	}
	var r req
	if err := utils.BindAny(c, &r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var plan subscriptions.SubscriptionPlan
	if err := database.DB.First(&plan, r.PlanID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	if !plan.IsActive {
		c.JSON(http.StatusForbidden, gin.H{"error": "plan is not active"})
		return
	}

	// Cancel overlapping pending/active subscriptions for this business
	database.DB.Model(&subscriptions.BusinessSubscription{}).
		Where("business_id = ? AND status IN ?", businessID,
			[]subscriptions.SubscriptionStatus{
				subscriptions.StatusPendingApproval,
				subscriptions.StatusActive,
				subscriptions.StatusTrial,
			}).
		Updates(map[string]any{"status": subscriptions.StatusCancelled, "cancelled_at": time.Now().UTC()})

	start := time.Now().UTC()
	end := start.AddDate(0, 0, plan.DurationDays)
	if plan.DurationDays == 0 {
		switch plan.Interval {
		case subscriptions.IntervalMonthly:
			end = start.AddDate(0, 1, 0)
		case subscriptions.IntervalQuarterly:
			end = start.AddDate(0, 3, 0)
		case subscriptions.IntervalSemiYear:
			end = start.AddDate(0, 6, 0)
		case subscriptions.IntervalYearly:
			end = start.AddDate(0, 12, 0)
		default:
			end = start.AddDate(0, 1, 0)
		}
	}

	sub := subscriptions.BusinessSubscription{
		BusinessID:       businessID,
		PlanID:           plan.ID,
		Status:           subscriptions.StatusPendingApproval,
		StartDate:        start,
		EndDate:          end,
		TrialEndDate:     nil,
		AutoRenew:        true,
		PricePaid:        plan.Price,
		CurrencyCode:     plan.CurrencyCode,
		PaymentMethod:    r.PaymentMethod,
		PaymentReference: r.PaymentReference,
	}

	if plan.TrialDays > 0 {
		trialEnd := start.AddDate(0, 0, plan.TrialDays)
		sub.TrialEndDate = &trialEnd
		sub.Status = subscriptions.StatusTrial
	}

	if err := database.DB.Create(&sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Plan").First(&sub, sub.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "subscription requested", "data": sub})
}

// VendorSubscriptionCancel cancels the vendor's active subscription.
func VendorSubscriptionCancel(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub subscriptions.BusinessSubscription
	if err := database.DB.Where("business_id = ? AND status = ?", businessID, subscriptions.StatusActive).
		First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "active subscription not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&sub).Updates(map[string]any{
		"status":       subscriptions.StatusCancelled,
		"cancelled_at": &now,
		"auto_renew":   false,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription cancelled"})
}

// VendorSubscriptionInvoices lists the vendor's billing invoices.
func VendorSubscriptionInvoices(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&subscriptions.SubscriptionInvoice{}).
		Where("business_id = ?", businessID).
		Preload("Plan").
		Order("created_at DESC")

	s := c.Query("status")
	if s != "" {
		q = q.Where("status = ?", subscriptions.InvoiceStatus(s))
	}

	utils.RespondPaginated[subscriptions.SubscriptionInvoice](c, q, "invoice_number", "amount", "created_at")
}

// VendorSubscriptionSwitch switches the vendor to a different plan (admin approval required).
func VendorSubscriptionSwitch(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type switchReq struct {
		PlanID uint `json:"plan_id" form:"plan_id" binding:"required"`
	}
	var r switchReq
	if err := utils.BindAny(c, &r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var plan subscriptions.SubscriptionPlan
	if err := database.DB.First(&plan, r.PlanID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}

	var sub subscriptions.BusinessSubscription
	if err := database.DB.Where("business_id = ? AND status = ?", businessID, subscriptions.StatusActive).
		First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "active subscription not found"})
		return
	}

	// Mark current as cancelled and create pending switch request
	now := time.Now().UTC()
	database.DB.Model(&sub).Updates(map[string]any{
		"status":       subscriptions.StatusCancelled,
		"cancelled_at": &now,
		"auto_renew":   false,
	})

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)
	switch plan.Interval {
	case subscriptions.IntervalQuarterly:
		end = start.AddDate(0, 3, 0)
	case subscriptions.IntervalSemiYear:
		end = start.AddDate(0, 6, 0)
	case subscriptions.IntervalYearly:
		end = start.AddDate(0, 12, 0)
	}

	newSub := subscriptions.BusinessSubscription{
		BusinessID:   businessID,
		PlanID:       plan.ID,
		Status:       subscriptions.StatusPendingApproval,
		StartDate:    start,
		EndDate:      end,
		AutoRenew:    true,
		PricePaid:    plan.Price,
		CurrencyCode: plan.CurrencyCode,
	}

	if plan.TrialDays > 0 {
		trialEnd := start.AddDate(0, 0, plan.TrialDays)
		newSub.TrialEndDate = &trialEnd
		newSub.Status = subscriptions.StatusTrial
	}

	if err := database.DB.Create(&newSub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Plan").First(&newSub, newSub.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "plan switch requested", "data": newSub})
}

// Ensure users package reference is used (for BusinessAccount type alignment).
var _ = users.BusinessAccount{}
var _ = vendors.VendorSettings{}
