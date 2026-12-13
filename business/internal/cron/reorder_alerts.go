package cron

import (
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/products"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var JobReorderAlerts = &Job{
	Name:     "reorder_alerts",
	Interval: time.Hour,
	Enabled:  true,
	Fn: func(db *gorm.DB) error {
		var lowStock []products.Product
		if err := db.Where("min_stock_alert > 0 AND stock_quantity <= min_stock_alert AND deleted_at IS NULL").Find(&lowStock).Error; err != nil {
			return err
		}
		for _, product := range lowStock {
			if err := createReorderAlert(db, product); err != nil {
				return err
			}
		}
		return nil
	},
}

func createReorderAlert(db *gorm.DB, product products.Product) error {
	reorderPoint := product.MinStockAlert
	suggestedQty := reorderPoint*2 - product.StockQuantity
	if suggestedQty < reorderPoint {
		suggestedQty = reorderPoint
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var count int64
	if err := db.Model(&notifications.Notification{}).
		Where("recipient_type = ? AND recipient_id = ? AND category = ? AND action_data->>'product_id' = ? AND created_at >= ?",
			notifications.RecipientBusiness, product.BusinessID, notifications.CategorySystemAlert,
			fmt.Sprint(product.ID), today).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	urgency := "normal"
	if product.StockQuantity <= 0 {
		urgency = "high"
	} else if product.StockQuantity <= reorderPoint*0.5 {
		urgency = "medium"
	}
	notification := notifications.Notification{
		RecipientType: notifications.RecipientBusiness,
		RecipientID:   &product.BusinessID,
		Channel:       notifications.ChannelInApp,
		Category:      notifications.CategorySystemAlert,
		Title:         "Reorder Required",
		Body:          fmt.Sprintf("%s stock (%.2f) is at or below the reorder point (%.2f). Suggested quantity: %.2f.", product.Name, product.StockQuantity, reorderPoint, suggestedQty),
		ActionType:    "OPEN_PRODUCT",
		ActionData: datatypes.NewJSONType(map[string]any{
			"product_id": product.ID, "current_stock": product.StockQuantity,
			"reorder_point": reorderPoint, "suggested_qty": suggestedQty,
			"urgency": urgency,
		}),
	}
	return db.Create(&notification).Error
}
