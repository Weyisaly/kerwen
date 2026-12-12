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
	"gorm.io/gorm"
)

// ==================== GIFT CARDS ====================

// PurchaseGiftCard purchases a new gift card.
func PurchaseGiftCard(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		RecipientEmail    string  `json:"recipient_email"`
		RecipientPhone    string  `json:"recipient_phone"`
		RecipientName     string  `json:"recipient_name"`
		Message           string  `json:"message"`
		Type              string  `json:"type"` // DIGITAL, PHYSICAL, PROMO
		DesignID          *uint   `json:"design_id"`
		Amount            float64 `json:"amount" binding:"required,gt=0"`
		CurrencyCode      string  `json:"currency_code"`
		ExpiresAt         *string `json:"expires_at"`
		DeliveryAddressID *uint   `json:"delivery_address_id"` // For physical cards
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.CurrencyCode == "" {
		req.CurrencyCode = "TMT"
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.ExpiresAt); err == nil {
			expiresAt = &t
		}
	}

	cardReq := orders.CreateGiftCardRequest{
		RecipientEmail:      req.RecipientEmail,
		RecipientPhone:      req.RecipientPhone,
		RecipientName:       req.RecipientName,
		Message:             req.Message,
		Type:                orders.GiftCardType(strings.ToUpper(req.Type)),
		DesignID:            req.DesignID,
		Amount:              req.Amount,
		CurrencyCode:        req.CurrencyCode,
		ExpiresAt:           expiresAt,
		DeliveryAddressID:   req.DeliveryAddressID,
	}

	giftCardService := orders.NewGiftCardService(database.DB)
	card, err := giftCardService.PurchaseGiftCard(&customerID, cardReq)
	if err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid amount"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Reload with design
	database.DB.Preload("Design").First(card, card.ID)

	c.JSON(http.StatusCreated, gin.H{"data": giftCardToResponse(*card)})
}

// GetGiftCards returns the customer's gift cards (purchased and received).
func GetGiftCards(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	giftCardService := orders.NewGiftCardService(database.DB)
	cards, total, err := giftCardService.GetGiftCardHistory(customerID, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(cards))
	for _, card := range cards {
		items = append(items, giftCardToResponse(card))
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

// GetGiftCard returns a specific gift card.
func GetGiftCard(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid gift card id"})
		return
	}

	var card orders.GiftCard
	// Check if customer is purchaser or recipient
	err = database.DB.Where("id = ? AND (purchaser_id = ? OR (recipient_email IN (SELECT email FROM customers WHERE id = ?) OR recipient_phone IN (SELECT phone FROM customers WHERE id = ?)))", id, customerID, customerID, customerID).
		Preload("Design").
		First(&card).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gift card not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": giftCardToDetailResponse(card)})
}

// GetGiftCardTransactions returns transactions for a gift card.
func GetGiftCardTransactions(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid gift card id"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	// Verify ownership
	var card orders.GiftCard
	if err := database.DB.Where("id = ? AND (purchaser_id = ? OR redeemed_by = ?)", id, customerID, customerID).First(&card).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gift card not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	transactions, total, err := orders.GetGiftCardTransactions(database.DB, uint(id), customerID, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(transactions))
	for _, t := range transactions {
		items = append(items, giftCardTransactionToResponse(t))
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

// GetGiftCardDesigns returns available gift card designs.
func GetGiftCardDesigns(c *gin.Context) {
	category := c.Query("category")
	activeOnly := c.Query("active_only") != "false"

	giftCardService := orders.NewGiftCardService(database.DB)
	designs, err := giftCardService.GetDesigns(category, activeOnly)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(designs))
	for _, d := range designs {
		items = append(items, designToResponse(d))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// CheckGiftCardBalance checks the balance of a gift card (public endpoint).
func CheckGiftCardBalance(c *gin.Context) {
	codeOrToken := strings.TrimSpace(c.Param("code"))
	if codeOrToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code or token required"})
		return
	}

	giftCardService := orders.NewGiftCardService(database.DB)
	balance, err := giftCardService.GetBalance(codeOrToken)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gift card not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": balance})
}

// RedeemGiftCard redeems a gift card for an order (used at checkout).
func RedeemGiftCard(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Token      string  `json:"token" binding:"required"` // Or code
		OrderID    uint    `json:"order_id" binding:"required"`
		Amount     float64 `json:"amount" binding:"required,gt=0"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	giftCardService := orders.NewGiftCardService(database.DB)
	if err := giftCardService.RedeemGiftCard(req.Token, customerID, req.OrderID, req.Amount); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid gift card or insufficient balance"})
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gift card not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "gift card redeemed successfully"})
}

// GetGiftCardBalance returns balance for a gift card owned by customer.
func GetGiftCardBalance(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid gift card id"})
		return
	}

	var card orders.GiftCard
	if err := database.DB.Where("id = ? AND (purchaser_id = ? OR redeemed_by = ?)", id, customerID, customerID).First(&card).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gift card not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	balance, _ := orders.CheckGiftCardBalance(database.DB, card.Code)
	c.JSON(http.StatusOK, gin.H{"data": balance})
}

// ==================== RESPONSE HELPERS ====================

func giftCardToResponse(card orders.GiftCard) gin.H {
	designName := card.DesignName
	designImage := ""

	var expiresAt *string
	if card.ExpiresAt != nil {
		t := card.ExpiresAt.Format(time.RFC3339)
		expiresAt = &t
	}

	return gin.H{
		"id":                card.ID,
		"code":              card.Code,
		"type":              string(card.Type),
		"design_name":       designName,
		"design_image":      designImage,
		"initial_amount":    card.InitialAmount,
		"current_balance":   card.CurrentBalance,
		"currency_code":     card.CurrencyCode,
		"status":            string(card.Status),
		"expires_at":        expiresAt,
		"recipient_name":    card.RecipientName,
		"recipient_email":   card.RecipientEmail,
		"recipient_phone":   card.RecipientPhone,
		"purchaser_id":      card.PurchaserID,
		"created_at":        card.CreatedAt,
	}
}

func giftCardToDetailResponse(card orders.GiftCard) gin.H {
	base := giftCardToResponse(card)

	var activatedAt, redeemedAt *string
	if card.ActivatedAt != nil {
		t := card.ActivatedAt.Format(time.RFC3339)
		activatedAt = &t
	}
	if card.RedeemedAt != nil {
		t := card.RedeemedAt.Format(time.RFC3339)
		redeemedAt = &t
	}

	base["message"] = card.Message
	base["activated_at"] = activatedAt
	base["redeemed_at"] = redeemedAt
	base["redeemed_by"] = card.RedeemedBy
	base["redeemed_order_id"] = card.RedeemedOrderID
	base["delivery_address_id"] = card.DeliveryAddressID
	base["tracking_number"] = card.TrackingNumber

	return base
}

func giftCardTransactionToResponse(t orders.GiftCardTransaction) gin.H {
	return gin.H{
		"id":               t.ID,
		"type":             string(t.Type),
		"amount":           t.Amount,
		"balance_after":    t.BalanceAfter,
		"reference_id":     t.ReferenceID,
		"reference_type":   t.ReferenceType,
		"description":      t.Description,
		"processed_at":     t.ProcessedAt,
		"created_at":       t.CreatedAt,
	}
}

func designToResponse(d orders.GiftCardDesign) gin.H {
	return gin.H{
		"id":                 d.ID,
		"name":               d.Name,
		"description":        d.Description,
		"category":           d.Category,
		"image_url":          d.ImageURL,
		"back_image_url":     d.BackImageURL,
		"thumbnail_url":      d.ThumbnailURL,
		"customizable_fields": d.CustomizableFields,
		"is_premium":         d.IsPremium,
		"sort_order":         d.SortOrder,
	}
}