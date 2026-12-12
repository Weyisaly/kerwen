package cron

import (
	"caravan/shared/pkg/models/products"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobLowStockAlerts notifies vendors about low-stock products.
var JobLowStockAlerts = &Job{
	Name:     "low_stock_alerts",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runLowStockAlerts,
}

func runLowStockAlerts(db *gorm.DB) error {
	// Find products at or below stock alert threshold
	var productList []products.Product
	if err := db.Where("min_stock_alert > 0 AND stock_quantity <= min_stock_alert AND is_active = ?", true).
		Find(&productList).Error; err != nil {
		return err
	}

	// Group by business for notifications
	businessAlerts := make(map[uint][]products.Product)
	for _, p := range productList {
		businessAlerts[p.BusinessID] = append(businessAlerts[p.BusinessID], p)
	}

	for bizID, bizProducts := range businessAlerts {
		log.Printf("low_stock_alerts: business %d has %d low-stock product(s)",
			bizID, len(bizProducts))

		for _, p := range bizProducts {
			log.Printf("  - %s (SKU: %s, stock: %.2f, alert: %.2f)",
				p.Name, p.SKU, p.StockQuantity, p.MinStockAlert)
		}
	}

	if len(productList) > 0 {
		log.Printf("low_stock_alerts: %d low-stock product(s) across %d business(es)",
			len(productList), len(businessAlerts))
	}
	return nil
}
