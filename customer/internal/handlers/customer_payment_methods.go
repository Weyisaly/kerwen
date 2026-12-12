package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/orders"
	"caravan/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ==================== SAVED PAYMENT METHODS ====================

// ListPaymentMethods returns all saved payment methods for the customer.
func ListPaymentMethods(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	methods, err := orders.GetSavedPaymentMethods(database.DB, customerID, false)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(methods))
	for _, m := range methods {
		resp := m.ToResponse()
		items = append(items, gin.H{
			"id":               resp.ID,
			"type":             resp.Type,
			"brand":            resp.Brand,
			"last4":            resp.Last4,
			"expiry_month":     resp.ExpiryMonth,
			"expiry_year":      resp.ExpiryYear,
			"cardholder_name":  resp.CardholderName,
			"wallet_type":      resp.WalletType,
			"bank_name":        resp.BankName,
			"account_last4":    resp.AccountLast4,
			"bnpl_provider":    resp.BNPLProvider,
			"is_default":       resp.IsDefault,
			"is_active":        resp.IsActive,
			"is_verified":      resp.IsVerified,
			"is_expired":       resp.IsExpired,
			"display_name":     resp.DisplayName,
			"last_used_at":     resp.LastUsedAt,
			"use_count":        resp.UseCount,
			"created_at":       resp.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// GetPaymentMethod returns a specific saved payment method.
func GetPaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method id"})
		return
	}

	var pm orders.SavedPaymentMethod
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&pm).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment method not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": pm.ToResponse()})
}

// SavePaymentMethod saves a new payment method (tokenized from gateway).
func SavePaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Type                     string  `json:"type" binding:"required"`        // CARD, WALLET, BANK_ACCOUNT, BNPL
		Brand                    string  `json:"brand"`                            // VISA, MASTERCARD, etc.
		Token                    string  `json:"token" binding:"required"`         // Gateway token
		Last4                    string  `json:"last4" binding:"required"`
		ExpiryMonth              int     `json:"expiry_month"`
		ExpiryYear               int     `json:"expiry_year"`
		CardholderName           string  `json:"cardholder_name"`
		WalletType               string  `json:"wallet_type"`                      // apple_pay, google_pay
		DeviceToken              string  `json:"device_token"`
		BankName                 string  `json:"bank_name"`
		AccountLast4             string  `json:"account_last4"`
		BNPLProvider             string  `json:"bnpl_provider"`
		Gateway                  string  `json:"gateway" binding:"required"`       // stripe, local_bank, etc.
		GatewayCustomerID        string  `json:"gateway_customer_id"`
		GatewayPaymentMethodID   string  `json:"gateway_payment_method_id"`
		IsDefault                bool    `json:"is_default"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate required fields based on type
	switch req.Type {
	case "CARD":
		if req.Last4 == "" || req.ExpiryMonth == 0 || req.ExpiryYear == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "card requires last4, expiry_month, expiry_year"})
			return
		}
		if req.ExpiryMonth < 1 || req.ExpiryMonth > 12 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid expiry month"})
			return
		}
	case "WALLET":
		if req.WalletType == "" || req.DeviceToken == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "wallet requires wallet_type and device_token"})
			return
		}
	case "BANK_ACCOUNT":
		if req.BankName == "" || req.AccountLast4 == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bank account requires bank_name and account_last4"})
			return
		}
	case "BNPL":
		if req.BNPLProvider == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bnpl requires bnpl_provider"})
			return
		}
	}

	pm := &orders.SavedPaymentMethod{
		CustomerID:             customerID,
		Type:                   orders.PaymentMethodType(req.Type),
		Brand:                  orders.PaymentMethodBrand(req.Brand),
		Token:                  req.Token,
		Last4:                  req.Last4,
		ExpiryMonth:            req.ExpiryMonth,
		ExpiryYear:             req.ExpiryYear,
		CardholderName:         req.CardholderName,
		WalletType:             req.WalletType,
		DeviceToken:            req.DeviceToken,
		BankName:               req.BankName,
		AccountLast4:           req.AccountLast4,
		BNPLProvider:           req.BNPLProvider,
		Gateway:                req.Gateway,
		GatewayCustomerID:      req.GatewayCustomerID,
		GatewayPaymentMethodID: req.GatewayPaymentMethodID,
		IsDefault:              req.IsDefault,
		IsActive:               true,
		IsVerified:             false, // Will be set after 3DS verification
	}

	if err := orders.SavePaymentMethod(database.DB, pm); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": pm.ToResponse()})
}

// UpdatePaymentMethod updates a saved payment method.
func UpdatePaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method id"})
		return
	}

	var req struct {
		CardholderName *string `json:"cardholder_name"`
		IsDefault      *bool   `json:"is_default"`
		IsActive       *bool   `json:"is_active"`
		Nickname       *string `json:"nickname"` // Custom name for the payment method
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.CardholderName != nil {
		updates["cardholder_name"] = *req.CardholderName
	}
	if req.IsDefault != nil {
		updates["is_default"] = *req.IsDefault
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.Nickname != nil {
		updates["nickname"] = *req.Nickname
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no fields to update"})
		return
	}

	if err := orders.UpdatePaymentMethod(database.DB, uint(id), customerID, updates); err != nil {
		utils.InternalError(c, err)
		return
	}

	var pm orders.SavedPaymentMethod
	database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&pm)
	c.JSON(http.StatusOK, gin.H{"data": pm.ToResponse()})
}

// DeletePaymentMethod deletes a saved payment method.
func DeletePaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method id"})
		return
	}

	if err := orders.DeletePaymentMethod(database.DB, uint(id), customerID); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "payment method deleted"})
}

// SetDefaultPaymentMethod sets a payment method as default.
func SetDefaultPaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method id"})
		return
	}

	if err := orders.SetDefaultPaymentMethod(database.DB, uint(id), customerID); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "default payment method updated"})
}

// GetDefaultPaymentMethod returns the default payment method.
func GetDefaultPaymentMethod(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	pm, err := orders.GetOrCreateDefaultPaymentMethod(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	if pm == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no default payment method set"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": pm.ToResponse()})
}

// GetPaymentGateways returns available payment gateways and methods.
func GetPaymentGateways(c *gin.Context) {
	configs := orders.DefaultGatewayConfigs()

	result := make([]gin.H, 0, len(configs))
	for _, cfg := range configs {
		if cfg.IsActive {
			result = append(result, gin.H{
				"type":                string(cfg.Type),
				"name":                cfg.Name,
				"supported_methods":   cfg.SupportedMethods,
				"supported_currencies": cfg.SupportedCurrencies,
				"min_amount":          cfg.MinAmount,
				"max_amount":          cfg.MaxAmount,
				"fee_percent":         cfg.FeePercent,
				"fee_fixed":           cfg.FeeFixed,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// CreatePaymentIntent creates a payment intent for checkout.
func CreatePaymentIntent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		OrderID                *uint   `json:"order_id"`
		Amount                 float64 `json:"amount" binding:"required,gt=0"`
		CurrencyCode           string  `json:"currency_code"`
		Gateway                string  `json:"gateway" binding:"required"`
		SavedPaymentMethodID   *uint   `json:"saved_payment_method_id"`
		PaymentMethodType      string  `json:"payment_method_type"` // card, wallet, bank_transfer, bnpl
		ReturnURL              string  `json:"return_url"`
		Description            string  `json:"description"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.CurrencyCode == "" {
		req.CurrencyCode = "TMT"
	}

	// Validate gateway
	configs := orders.DefaultGatewayConfigs()
	gatewayType := orders.PaymentGatewayType(req.Gateway)
	cfg, ok := configs[gatewayType]
	if !ok || !cfg.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or inactive gateway"})
		return
	}

	// Check amount limits
	if req.Amount < cfg.MinAmount || req.Amount > cfg.MaxAmount {
		c.JSON(http.StatusBadRequest, gin.H{"error": "amount out of gateway limits"})
		return
	}

	// Validate payment method
	if req.SavedPaymentMethodID != nil {
		var pm orders.SavedPaymentMethod
		if err := database.DB.Where("id = ? AND customer_id = ? AND is_active = ?", *req.SavedPaymentMethodID, customerID, true).First(&pm).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method"})
			return
		}
		// Check if payment method type matches gateway
		methodSupported := false
		for _, m := range cfg.SupportedMethods {
			if m == string(pm.Type) || (pm.Type == orders.PaymentMethodTypeCard && m == "card") {
				methodSupported = true
				break
			}
		}
		if !methodSupported {
			c.JSON(http.StatusBadRequest, gin.H{"error": "payment method not supported by gateway"})
			return
		}
		req.PaymentMethodType = string(pm.Type)
	}

	intent := &orders.PaymentIntent{
		CustomerID:            customerID,
		OrderID:               req.OrderID,
		Gateway:               gatewayType,
		Amount:                req.Amount,
		CurrencyCode:          req.CurrencyCode,
		Status:                orders.PaymentIntentStatusCreated,
		SavedPaymentMethodID:  req.SavedPaymentMethodID,
		PaymentMethodType:     req.PaymentMethodType,
		ReturnURL:             req.ReturnURL,
		Description:           req.Description,
		Metadata:              datatypes.NewJSONType(map[string]any{}),
	}

	if err := database.DB.Create(intent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// TODO: Call actual gateway to create intent
	// Mock response for now
	clientSecret := "pi_mock_" + strconv.FormatUint(uint64(intent.ID), 10)
	nextAction := map[string]any{
		"type":        "redirect",
		"redirect_url": "https://pay.example.com/pi_" + strconv.FormatUint(uint64(intent.ID), 10),
	}

	database.DB.Model(intent).Updates(map[string]any{
		"client_secret": clientSecret,
		"next_action":   datatypes.NewJSONType(nextAction),
		"status":        orders.PaymentIntentStatusRequiresAction,
	})

	c.JSON(http.StatusOK, gin.H{
		"payment_intent": gin.H{
			"id":              intent.ID,
			"client_secret":   clientSecret,
			"next_action":     nextAction,
			"amount":          intent.Amount,
			"currency":        intent.CurrencyCode,
			"status":          intent.Status,
			"gateway":         intent.Gateway,
		},
	})
}

// GetPaymentIntent returns a payment intent status.
func GetPaymentIntent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid intent id"})
		return
	}

	var intent orders.PaymentIntent
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Refunds").
		First(&intent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment intent not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": paymentIntentToResponse(&intent)})
}

// ConfirmPaymentIntent confirms a payment intent (after 3DS, redirect).
func ConfirmPaymentIntent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid intent id"})
		return
	}

	var intent orders.PaymentIntent
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&intent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment intent not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if intent.Status != orders.PaymentIntentStatusRequiresAction && intent.Status != orders.PaymentIntentStatusCreated {
		c.JSON(http.StatusConflict, gin.H{"error": "payment intent cannot be confirmed"})
		return
	}

	var req struct {
		PaymentMethodID string `json:"payment_method_id"`
		ThreeDSResult   string `json:"three_ds_result"`
	}
	utils.BindAny(c, &req)

	// TODO: Call actual gateway to confirm
	// Mock success
	now := time.Now().UTC()
	intent.Status = orders.PaymentIntentStatusSucceeded
	intent.ProcessedAt = &now

	if err := database.DB.Save(&intent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// If linked to order, update order payment status
	if intent.OrderID != nil {
		var order orders.Order
		if err := database.DB.First(&order, *intent.OrderID).Error; err == nil {
			order.PaymentStatus = orders.PaymentPaid
			order.IsPaid = true
			paidAt := now
			order.PaidAt = &paidAt
			database.DB.Save(&order)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "payment confirmed",
		"payment_intent": paymentIntentToResponse(&intent),
	})
}

// CancelPaymentIntent cancels a payment intent.
func CancelPaymentIntent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid intent id"})
		return
	}

	var intent orders.PaymentIntent
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&intent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment intent not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if intent.Status == orders.PaymentIntentStatusSucceeded {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot cancel succeeded payment"})
		return
	}

	intent.Status = orders.PaymentIntentStatusCancelled
	if err := database.DB.Save(&intent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "payment cancelled"})
}

// RefundPayment initiates a refund for a payment.
func RefundPayment(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid intent id"})
		return
	}

	var intent orders.PaymentIntent
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&intent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment intent not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if !intent.CanRefund() {
		c.JSON(http.StatusConflict, gin.H{"error": "payment cannot be refunded"})
		return
	}

	var req struct {
		Amount float64 `json:"amount" binding:"required,gt=0"`
		Reason string  `json:"reason"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Amount > intent.GetRemainingRefundable() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refund amount exceeds remaining refundable"})
		return
	}

	// TODO: Call actual gateway to refund
	// Mock refund
	refund := &orders.PaymentRefund{
		PaymentIntentID: intent.ID,
		GatewayRefundID: "re_mock_" + strconv.FormatUint(uint64(intent.ID), 10),
		Amount:          req.Amount,
		CurrencyCode:    intent.CurrencyCode,
		Reason:          req.Reason,
		Status:          "SUCCEEDED",
		ProcessedAt:     ptrTime(time.Now().UTC()),
	}

	if err := database.DB.Create(refund).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update intent refunded amount
	intent.RefundedAmount += req.Amount
	if intent.RefundedAmount >= intent.Amount {
		intent.Status = orders.PaymentIntentStatusRefunded
	} else {
		intent.Status = orders.PaymentIntentStatusPartiallyRefunded
	}
	database.DB.Save(&intent)

	c.JSON(http.StatusOK, gin.H{
		"message": "refund initiated",
		"refund":  refundToResponse(refund),
	})
}

// GetPaymentIntentHistory returns paginated payment intent history.
func GetPaymentIntentHistory(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := database.DB.Where("customer_id = ?", customerID).
		Preload("Refunds").
		Order("created_at DESC")

	if status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	q.Model(&orders.PaymentIntent{}).Count(&total)

	var intents []orders.PaymentIntent
	q.Limit(limit).Offset(offset).Find(&intents)

	items := make([]gin.H, 0, len(intents))
	for i := range intents {
		items = append(items, paymentIntentToResponse(&intents[i]))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// ==================== RESPONSE HELPERS ====================

func paymentIntentToResponse(p *orders.PaymentIntent) gin.H {
	refunds := make([]gin.H, 0, len(p.Refunds))
	for _, r := range p.Refunds {
		refunds = append(refunds, refundToResponse(&r))
	}

	return gin.H{
		"id":                     p.ID,
		"gateway":                string(p.Gateway),
		"gateway_intent_id":      p.GatewayIntentID,
		"amount":                 p.Amount,
		"currency_code":          p.CurrencyCode,
		"status":                 string(p.Status),
		"payment_method_type":    p.PaymentMethodType,
		"saved_payment_method_id": p.SavedPaymentMethodID,
		"client_secret":          p.ClientSecret,
		"next_action":            p.NextAction.Data(),
		"return_url":             p.ReturnURL,
		"description":            p.Description,
		"processed_at":           p.ProcessedAt,
		"failed_at":              p.FailedAt,
		"failed_reason":          p.FailedReason,
		"refunded_amount":        p.RefundedAmount,
		"refunds":                refunds,
		"created_at":             p.CreatedAt,
		"updated_at":             p.UpdatedAt,
	}
}

func refundToResponse(r *orders.PaymentRefund) gin.H {
	return gin.H{
		"id":                  r.ID,
		"gateway_refund_id":   r.GatewayRefundID,
		"amount":              r.Amount,
		"currency_code":       r.CurrencyCode,
		"reason":              r.Reason,
		"status":              r.Status,
		"processed_at":        r.ProcessedAt,
		"failed_reason":       r.FailedReason,
		"created_at":          r.CreatedAt,
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}