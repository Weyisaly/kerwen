package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Subscription & Billing
// ---------------------------------------------------------------

// PharmacySubscriptionGet returns the pharmacy's current subscription.
func PharmacySubscriptionGet(c *gin.Context) {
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

	c.JSON(http.StatusOK, gin.H{"data": sub})
}

// PharmacySubscriptionPlans returns available subscription plans for pharmacies.
func PharmacySubscriptionPlans(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Get pharmacy's business to filter plans by country
	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var plans []subscriptions.SubscriptionPlan
	q := database.DB.Where("is_active = ?", true)
	// Filter by business's country
	if biz.CountryID != nil {
		q = q.Where("country_id = ? OR country_id IS NULL", *biz.CountryID)
	} else {
		q = q.Where("country_id IS NULL")
	}
	q.Order("sort_order ASC, price ASC").Find(&plans)

	c.JSON(http.StatusOK, gin.H{"data": plans})
}

// PharmacySubscriptionRequest requests a new subscription or changes current one.
func PharmacySubscriptionRequest(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type requestReq struct {
		PlanID uint `json:"plan_id" form:"plan_id" binding:"required"`
	}
	var req requestReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var plan subscriptions.SubscriptionPlan
	if err := database.DB.First(&plan, req.PlanID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}

	// Check if there's an active subscription
	var existingSub subscriptions.BusinessSubscription
	if err := database.DB.Where("business_id = ? AND status IN ?", businessID, []subscriptions.SubscriptionStatus{
		subscriptions.StatusActive,
		subscriptions.StatusTrial,
	}).First(&existingSub).Error; err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "active subscription already exists"})
		return
	}

	sub := subscriptions.BusinessSubscription{
		BusinessID:    businessID,
		PlanID:        plan.ID,
		Status:        subscriptions.StatusPendingPayment,
		StartDate:     time.Now().UTC(),
		EndDate:       time.Now().UTC().AddDate(0, 1, 0), // 1 month default
		PricePaid:     plan.Price,
		CurrencyCode:  plan.CurrencyCode,
		PaymentMethod: "ADMIN",
		AutoRenew:     true,
	}
	// Copy country from business
	var biz users.BusinessAccount
	if err := database.DB.Select("country_id").First(&biz, businessID).Error; err == nil {
		sub.CountryID = biz.CountryID
	}

	if err := database.DB.Create(&sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Plan").First(&sub, sub.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "subscription requested", "data": sub})
}

// PharmacySubscriptionCancel cancels the pharmacy's current subscription.
func PharmacySubscriptionCancel(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub subscriptions.BusinessSubscription
	if err := database.DB.Where("business_id = ? AND status IN ?", businessID, []subscriptions.SubscriptionStatus{
		subscriptions.StatusActive,
		subscriptions.StatusTrial,
	}).First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active subscription to cancel"})
		return
	}

	sub.Status = subscriptions.StatusCancelled
	now := time.Now().UTC()
	sub.CancelledAt = &now
	sub.EndDate = now

	if err := database.DB.Save(&sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription cancelled"})
}

// PharmacySubscriptionInvoices returns the pharmacy's subscription invoices.
func PharmacySubscriptionInvoices(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var invoices []subscriptions.SubscriptionInvoice
	database.DB.Where("business_id = ?", businessID).
		Order("created_at DESC").
		Find(&invoices)

	c.JSON(http.StatusOK, gin.H{"data": invoices})
}

// PharmacySubscriptionSwitch switches the pharmacy to a different plan.
func PharmacySubscriptionSwitch(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type switchReq struct {
		PlanID    uint `json:"plan_id" form:"plan_id" binding:"required"`
		Prorate   bool `json:"prorate" form:"prorate"`
		Immediate bool `json:"immediate" form:"immediate"`
	}
	var req switchReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var plan subscriptions.SubscriptionPlan
	if err := database.DB.First(&plan, req.PlanID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}

	var sub subscriptions.BusinessSubscription
	if err := database.DB.Where("business_id = ? AND status IN ?", businessID, []subscriptions.SubscriptionStatus{
		subscriptions.StatusActive,
		subscriptions.StatusTrial,
	}).First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active subscription to switch"})
		return
	}

	sub.PlanID = plan.ID
	sub.PricePaid = plan.Price
	sub.CurrencyCode = plan.CurrencyCode

	if req.Immediate {
		sub.StartDate = time.Now().UTC()
	}

	if err := database.DB.Save(&sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Plan").First(&sub, sub.ID)
	c.JSON(http.StatusOK, gin.H{"message": "subscription switched", "data": sub})
}
