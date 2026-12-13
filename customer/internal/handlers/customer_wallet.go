package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ==================== WALLET ====================

// GetWallet returns the customer's wallet.
func GetWallet(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	wallet, err := users.GetOrCreateWallet(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// Preload recent transactions
	var transactions []users.WalletTransaction
	database.DB.Where("wallet_id = ?", wallet.ID).
		Order("created_at DESC").
		Limit(10).
		Find(&transactions)

	c.JSON(http.StatusOK, gin.H{
		"wallet":       walletToResponse(wallet),
		"transactions": transactionsToResponse(transactions),
	})
}

// GetWalletTransactions returns paginated transaction history.
func GetWalletTransactions(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	wallet, err := users.GetOrCreateWallet(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	txTypeStr := c.Query("type")

	var txType *users.WalletTransactionType
	if txTypeStr != "" {
		t := users.WalletTransactionType(txTypeStr)
		txType = &t
	}

	transactions, total, err := users.GetTransactions(database.DB, wallet.ID, page, limit, txType)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": transactionsToResponse(transactions),
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// TopupWallet initiates a wallet top-up (creates payment intent).
func TopupWallet(c *gin.Context) {
	customerPaymentsUnavailable(c)
	return
	customerID := middleware.GetUserID(c)

	var req struct {
		Amount          float64 `json:"amount" binding:"required,gt=0"`
		PaymentMethodID *uint   `json:"payment_method_id"`
		Gateway         string  `json:"gateway" binding:"required"` // stripe, local_bank, etc.
		ReturnURL       string  `json:"return_url"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate amount
	if req.Amount < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "minimum topup amount is 1 TMT"})
		return
	}
	if req.Amount > 1000000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "maximum topup amount is 1,000,000 TMT"})
		return
	}

	wallet, err := users.GetOrCreateWallet(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// Create payment intent
	intent := &orders.PaymentIntent{
		CustomerID:   customerID,
		Gateway:      orders.PaymentGatewayType(req.Gateway),
		Amount:       req.Amount,
		CurrencyCode: wallet.CurrencyCode,
		Status:       orders.PaymentIntentStatusCreated,
		Description:  "Wallet top-up",
		ReturnURL:    req.ReturnURL,
		Metadata: datatypes.NewJSONType(map[string]any{
			"type":      "topup",
			"wallet_id": wallet.ID,
		}),
	}

	if req.PaymentMethodID != nil {
		intent.SavedPaymentMethodID = req.PaymentMethodID
		intent.PaymentMethodType = "card"
	}

	if err := database.DB.Create(intent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// TODO: Call actual gateway to create intent
	// For now, return mock response
	clientSecret := "pi_mock_" + strconv.FormatUint(uint64(intent.ID), 10)
	nextAction := map[string]any{
		"type":         "redirect",
		"redirect_url": "https://pay.example.com/pi_" + strconv.FormatUint(uint64(intent.ID), 10),
	}

	database.DB.Model(intent).Updates(map[string]any{
		"client_secret": clientSecret,
		"next_action":   datatypes.NewJSONType(nextAction),
		"status":        orders.PaymentIntentStatusRequiresAction,
	})

	c.JSON(http.StatusOK, gin.H{
		"payment_intent": gin.H{
			"id":            intent.ID,
			"client_secret": clientSecret,
			"next_action":   nextAction,
			"amount":        intent.Amount,
			"currency":      intent.CurrencyCode,
			"status":        intent.Status,
		},
	})
}

// ConfirmTopup confirms a wallet top-up payment.
func ConfirmTopup(c *gin.Context) {
	customerPaymentsUnavailable(c)
	return
	customerID := middleware.GetUserID(c)

	intentIDStr := strings.TrimSpace(c.Param("id"))
	intentID, err := strconv.ParseUint(intentIDStr, 10, 64)
	if err != nil || intentID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid intent id"})
		return
	}

	var intent orders.PaymentIntent
	if err := database.DB.Where("id = ? AND customer_id = ?", intentID, customerID).First(&intent).Error; err != nil {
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

	// TODO: Call actual gateway to confirm
	// For now, mock success
	now := time.Now().UTC()
	intent.Status = orders.PaymentIntentStatusSucceeded
	intent.ProcessedAt = &now

	if err := database.DB.Save(&intent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Credit wallet
	wallet, err := users.GetOrCreateWallet(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	tx, err := wallet.Credit(database.DB, intent.Amount, users.WalletTransactionTypeTopup, &intent.ID, "PAYMENT_INTENT", "Wallet top-up via "+string(intent.Gateway), map[string]any{
		"payment_intent_id": intent.ID,
		"gateway":           intent.Gateway,
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":     "wallet topped up successfully",
		"wallet":      walletToResponse(wallet),
		"transaction": walletTransactionToResponse(tx),
	})
}

func customerPaymentsUnavailable(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": gin.H{
		"code":    "customer_payment_unavailable",
		"message": "customer payment processing is intentionally disabled until a payment provider is configured; no charge, refund, or wallet credit was made",
	}})
}

// GetWalletBalance returns just the balance (for quick checks).
func GetWalletBalance(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	wallet, err := users.GetOrCreateWallet(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"balance":        wallet.Balance,
		"currency_code":  wallet.CurrencyCode,
		"frozen_balance": wallet.FrozenBalance,
		"available":      wallet.Balance - wallet.FrozenBalance,
	})
}

// ==================== RESPONSE HELPERS ====================

func walletToResponse(w *users.CustomerWallet) gin.H {
	return gin.H{
		"id":                w.ID,
		"balance":           w.Balance,
		"currency_code":     w.CurrencyCode,
		"frozen_balance":    w.FrozenBalance,
		"available_balance": w.Balance - w.FrozenBalance,
		"created_at":        w.CreatedAt,
		"updated_at":        w.UpdatedAt,
	}
}

func transactionsToResponse(txns []users.WalletTransaction) []gin.H {
	result := make([]gin.H, 0, len(txns))
	for _, t := range txns {
		result = append(result, walletTransactionToResponse(&t))
	}
	return result
}

func walletTransactionToResponse(t *users.WalletTransaction) gin.H {
	return gin.H{
		"id":             t.ID,
		"type":           string(t.Type),
		"status":         string(t.Status),
		"amount":         t.Amount,
		"balance_after":  t.BalanceAfter,
		"reference_id":   t.ReferenceID,
		"reference_type": t.ReferenceType,
		"description":    t.Description,
		"processed_at":   t.ProcessedAt,
		"failed_reason":  t.FailedReason,
		"created_at":     t.CreatedAt,
	}
}
