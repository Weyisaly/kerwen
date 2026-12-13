package cron

import (
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/products"
	"log"
	"time"

	"gorm.io/datatypes"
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
	err := db.Where("recipient_type = ? AND recipient_id = ? AND title = ? AND created_at >= ?",
		notifications.RecipientBusiness, businessID, "Product Expiring Soon", today).First(&existing).Error
	if err == nil {
		return // Already alerted today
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
		RecipientType: notifications.RecipientBusiness,
		RecipientID:   &businessID,
		Channel:       notifications.ChannelInApp,
		Category:      notifications.CategorySystemAlert,
		Title:         title,
		Body:          body,
		ActionType:    "OPEN_PRODUCT",
		ActionData:    datatypes.NewJSONType(map[string]any{"product_id": productID, "days_left": daysLeft}),
	}
	if err := db.Create(&notif).Error; err != nil {
		log.Printf("expiry_check: failed to create notification for product %d: %v", productID, err)
	}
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
