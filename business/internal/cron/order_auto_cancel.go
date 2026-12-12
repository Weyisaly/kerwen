package cron

import (
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"log"
	"strconv"
	"time"

	"gorm.io/gorm"
)

// JobOrderAutoCancel cancels pending orders older than N hours and restores stock.
var JobOrderAutoCancel = &Job{
	Name:     "order_auto_cancel",
	Interval: 30 * time.Minute,
	Enabled:  true,
	Fn:       runOrderAutoCancel,
}

func runOrderAutoCancel(db *gorm.DB) error {
	now := time.Now().UTC()
	autoCancelHours := 24 // Configurable via env

	cutoff := now.Add(-time.Duration(autoCancelHours) * time.Hour)

	// Find pending orders older than cutoff
	var orderList []orders.Order
	if err := db.Where("status = ? AND created_at <= ?",
		orders.StatusPending, cutoff).Find(&orderList).Error; err != nil {
		return err
	}

	for i := range orderList {
		o := &orderList[i]

		tx := db.Begin()

		// Cancel the order
		if err := tx.Model(o).Updates(map[string]any{
			"status":        orders.StatusCancelled,
			"cancelled_at":  &now,
			"cancel_reason": "auto_cancelled: no action within " + strconv.Itoa(autoCancelHours) + " hours",
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("order_auto_cancel: failed to cancel order %s: %v", o.Code, err)
			continue
		}

		// Restore product/variant stock
		for _, item := range o.Items {
			if item.VariantID != nil && *item.VariantID != 0 {
				if err := tx.Model(&products.ProductVariant{}).
					Where("id = ?", *item.VariantID).
					UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", item.Quantity)).Error; err != nil {
					tx.Rollback()
					log.Printf("order_auto_cancel: failed to restore variant %d stock: %v", *item.VariantID, err)
					continue
				}
			} else if item.ProductID != nil && *item.ProductID != 0 {
				if err := tx.Model(&products.Product{}).
					Where("id = ?", *item.ProductID).
					UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", item.Quantity)).Error; err != nil {
					tx.Rollback()
					log.Printf("order_auto_cancel: failed to restore product %d stock: %v", *item.ProductID, err)
					continue
				}
			}
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("order_auto_cancel: commit failed for order %s: %v", o.Code, err)
			continue
		}

		log.Printf("order_auto_cancel: order %s auto-cancelled and stock restored", o.Code)
	}

	if len(orderList) > 0 {
		log.Printf("order_auto_cancel: %d order(s) auto-cancelled", len(orderList))
	}
	return nil
}
