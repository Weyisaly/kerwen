package cron

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"context"
	"log"
	"time"

	"gorm.io/gorm"
)

var JobExpiryCheck = &Job{
	Name:     "expiry_check",
	Interval: 30 * time.Minute,
	Enabled:  true,
	Fn: func(db *gorm.DB) error {
		now := time.Now().UTC()

		// Find perishable products expiring in 0-3 days
		var expiring []products.Product
		err := db.Where("is_perishable = ? AND expiry_date IS NOT NULL AND expiry_date <= ? AND expiry_date >= ? AND deleted_at IS NULL",
			true, now.Add(72*time.Hour), now).
			Find(&expiring).Error
		if err != nil {
			return err
		}

		for _, p := range expiring {
			daysLeft := int(p.ExpiryDate.Sub(now).Hours() / 24)

			// Create notification for vendor
			createExpiryAlert(db, p.BusinessID, p.ID, p.Name, daysLeft)

			// Auto-discount if 1-2 days left and no discount already
			if daysLeft <= 2 && p.DiscountPrice == nil {
				discount := p.BasePrice * 0.7 // 30% off
				if err := db.Model(&p).Update("discount_price", discount).Error; err != nil {
					log.Printf("expiry_check: failed to set auto-discount for product %d: %v", p.ID, err)
				}
				log.Printf("expiry_check: auto-discount applied to product %d (%s) - %d days left", p.ID, p.Name, daysLeft)
			}
		}
		return nil
	},
}

func createExpiryAlert(db *gorm.DB, businessID uint, productID uint, productName string, daysLeft int) {
	// Check if alert already exists for this product today
	var existing notifications.Notification
	today := time.Now().UTC().Truncate(24 * time.Hour)
	err := db.Where("business_id = ? AND type = ? AND reference_id = ? AND created_at >= ?",
		businessID, "EXPIRY_ALERT", productID, today).First(&existing).Error
	if err == nil {
		return // Already alerted today
	}

	priority := "NORMAL"
	if daysLeft <= 1 {
		priority = "URGENT"
	} else if daysLeft <= 2 {
		priority = "HIGH"
	}

	title := "Product Expiring Soon"
	body := ""
	if daysLeft <= 0 {
		body = "Product \"" + productName + "\" has EXPIRED today!"
	} else if daysLeft == 1 {
		body = "Product \"" + productName + "\" expires TOMORROW!"
	} else {
		body = "Product \"" + productName + "\" expires in " + itoa(daysLeft) + " days."
	}

	notif := notifications.Notification{
		BusinessID:    &businessID,
		Type:          "EXPIRY_ALERT",
		Title:         title,
		Body:          body,
		Priority:      priority,
		ReferenceID:   &productID,
		ReferenceType: stringPtr("PRODUCT"),
		IsSent:        false,
	}
	db.Create(&notif)

	// Also send push notification if business has push token
	var biz users.BusinessAccount
	if err := db.Select("push_token").First(&biz, businessID).Error; err == nil && biz.PushToken != "" {
		// Push notification would be sent via external service
		// For now, mark as sent
		db.Model(&notif).Update("is_sent", true)
	}
}

func createReorderAlert(db *gorm.DB, businessID uint, productID uint, productName string, currentStock, reorderPoint, reorderQty float64) {
	// Check if alert already exists for this product today
	var existing notifications.Notification
	today := time.Now().UTC().Truncate(24 * time.Hour)
	err := db.Where("business_id = ? AND type = ? AND reference_id = ? AND created_at >= ?",
		businessID, "REORDER_ALERT", productID, today).First(&existing).Error
	if err == nil {
		return // Already alerted today
	}

	priority := "NORMAL"
	if currentStock <= 0 {
		priority = "URGENT"
	} else if currentStock <= reorderPoint*0.5 {
		priority = "HIGH"
	}

	title := "Reorder Needed"
	body := "Product \"" + productName + "\" stock (" + ftoa(currentStock) + ") is at or below reorder point (" + ftoa(reorderPoint) + ")."
	if reorderQty > 0 {
		body += " Suggested order quantity: " + ftoa(reorderQty) + "."
	}

	notif := notifications.Notification{
		BusinessID:    &businessID,
		Type:          "REORDER_ALERT",
		Title:         title,
		Body:          body,
		Priority:      priority,
		ReferenceID:   &productID,
		ReferenceType: stringPtr("PRODUCT"),
		IsSent:        false,
	}
	db.Create(&notif)

	var biz users.BusinessAccount
	if err := db.Select("push_token").First(&biz, businessID).Error; err == nil && biz.PushToken != "" {
		db.Model(&notif).Update("is_sent", true)
	}
}

func createAutoPO(db *gorm.DB, product products.Product) {
	// This would create a purchase order automatically
	// For now, just log it
	log.Printf("auto_po: Would create PO for product %d (%s), qty: %.2f", product.ID, product.Name, product.SuggestedReorderQty())
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [20]byte
	n := len(buf)
	for i > 0 {
		n--
		buf[n] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		n--
		buf[n] = '-'
	}
	return string(buf[n:])
}

func ftoa(f float64) string {
	// Simple float to string without scientific notation
	if f == float64(int64(f)) {
		return itoa(int(f))
	}
	// For decimal values, use a simple approach
	return ""
}

func stringPtr(s string) *string {
	return &s
}
