package cron

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/products"
	"log"
	"time"

	"gorm.io/gorm"
)

var JobReorderAlerts = &Job{
	Name:     "reorder_alerts",
	Interval: 1 * time.Hour,
	Enabled:  true,
	Fn: func(db *gorm.DB) error {
		// Products where stock <= reorder_point
		var lowStock []products.Product
		err := db.Where("reorder_point > 0 AND stock_quantity <= reorder_point AND deleted_at IS NULL").
			Find(&lowStock).Error
		if err != nil {
			return err
		}

		for _, p := range lowStock {
			createReorderAlert(db, p.BusinessID, p.ID, p.Name, p.StockQuantity, p.ReorderPoint, p.SuggestedReorderQty())

			// Auto-create PO suggestion if supplier configured (placeholder for Phase 2)
			if p.ReorderQty > 0 {
				createReorderSuggestion(db, p)
			}
		}
		return nil
	},
}

func createReorderAlert(db *gorm.DB, businessID uint, productID uint, productName string, currentStock, reorderPoint, suggestedQty float64) {
	// Check if alert already exists for this product today
	var existing notifications.Notification
	today := time.Now().UTC().Truncate(24 * time.Hour)
	err := db.Where("business_id = ? AND type = ? AND reference_id = ? AND created_at >= ?",
		businessID, "REORDER_ALERT", productID, today).First(&existing).Error

	if err == nil {
		return // Alert already exists today
	}

	urgency := "normal"
	if currentStock <= 0 {
		urgency = "high"
	} else if currentStock <= reorderPoint*0.5 {
		urgency = "medium"
	}

	alert := notifications.Notification{
		BusinessID:    &businessID,
		Type:          "REORDER_ALERT",
		Title:         "Reorder Required",
		Message:       productName + " stock (" + ftoa(currentStock) + ") at or below reorder point (" + ftoa(reorderPoint) + ")",
		ReferenceID:   &productID,
		ReferenceType: "product",
		Priority:      urgency,
		Metadata: map[string]any{
			"product_id":    productID,
			"current_stock": currentStock,
			"reorder_point": reorderPoint,
			"suggested_qty": suggestedQty,
			"product_name":  productName,
		},
	}
	db.Create(&alert)
}

func createReorderSuggestion(db *gorm.DB, p products.Product) {
	// Placeholder for Phase 2: Auto-create Purchase Order draft
	// This would create a PO in DRAFT status for the vendor to review
	log.Printf("Reorder suggestion for product %d (qty: %.2f)", p.ID, p.SuggestedReorderQty())
}

func ftoa(f float64) string {
	// Simple float to string for notification
	if f == float64(int64(f)) {
		return itoa(int64(f))
	}
	return "0"
}

func itoa(i int64) string {
	if i == 0 {
		return "0"
	}
	sign := ""
	if i < 0 {
		sign = "-"
		i = -i
	}
	digits := make([]byte, 0, 20)
	for i > 0 {
		digits = append(digits, byte('0'+i%10))
		i /= 10
	}
	for j := 0; j < len(digits)/2; j++ {
		digits[j], digits[len(digits)-1-j] = digits[len(digits)-1-j], digits[j]
	}
	return sign + string(digits)
}
