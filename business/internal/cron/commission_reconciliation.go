package cron

import (
	"fmt"

	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/vendors"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobCommissionReconciliation reconciles platform commissions from completed orders.
var JobCommissionReconciliation = &Job{
	Name:     "commission_reconciliation",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runCommissionReconciliation,
}

func runCommissionReconciliation(db *gorm.DB) error {
	now := time.Now().UTC()
	yesterday := now.Add(-24 * time.Hour)

	// Find orders completed yesterday with commission not yet reconciled
	var completedOrders []orders.Order
	if err := db.Where("status = ? AND completed_at >= ? AND completed_at < ?",
		"COMPLETED", yesterday, now).Find(&completedOrders).Error; err != nil {
		return err
	}

	for i := range completedOrders {
		o := &completedOrders[i]

		// Get vendor settings for commission percent
		var settings vendors.VendorSettings
		if err := db.Where("business_id = ?", o.BusinessID).First(&settings).Error; err != nil {
			log.Printf("commission_reconciliation: no settings for business %d", o.BusinessID)
			continue
		}

		commissionPercent := settings.CommissionPercent
		if commissionPercent <= 0 {
			continue // No commission configured
		}

		commissionAmount := o.TotalAmount * (commissionPercent / 100.0)
		netAmount := o.TotalAmount - commissionAmount

		tx := db.Begin()

		// Create COMMISSION earning (DEBIT - deduction from vendor)
		earning := vendors.VendorEarning{
			BusinessID:       o.BusinessID,
			Type:             "COMMISSION",
			Status:           "PAYABLE", // Commission is immediate
			Direction:        "DEBIT",
			GrossAmount:      commissionAmount,
			CommissionAmount: 0, // This IS the commission
			NetAmount:        commissionAmount,
			CurrencyCode:     o.CurrencyCode,
			ReferenceType:    "ORDER",
			ReferenceID:      &o.ID,
			ReferenceCode:    o.Code,
			OccurredAt:       o.CompletedAt,
			PayableAt:        &now,
			Description:      fmt.Sprintf("Platform commission for order %s", o.Code),
		}

		if err := tx.Create(&earning).Error; err != nil {
			tx.Rollback()
			log.Printf("commission_reconciliation: failed to create commission earning for order %s: %v", o.Code, err)
			continue
		}

		// Create SALE earning (CREDIT - vendor's share)
		saleEarning := vendors.VendorEarning{
			BusinessID:       o.BusinessID,
			Type:             "SALE",
			Status:           "PENDING", // Will become payable after settlement period
			Direction:        "CREDIT",
			GrossAmount:      o.TotalAmount,
			CommissionAmount: commissionAmount,
			NetAmount:        netAmount,
			CurrencyCode:     o.CurrencyCode,
			ReferenceType:    "ORDER",
			ReferenceID:      &o.ID,
			ReferenceCode:    o.Code,
			OccurredAt:       o.CompletedAt,
			PayableAt:        nil, // Set by earnings_settlement job
			Description:      fmt.Sprintf("Sale from order %s", o.Code),
		}

		if err := tx.Create(&saleEarning).Error; err != nil {
			tx.Rollback()
			log.Printf("commission_reconciliation: failed to create sale earning for order %s: %v", o.Code, err)
			continue
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("commission_reconciliation: commit failed for order %s: %v", o.Code, err)
			continue
		}

		log.Printf("commission_reconciliation: order %s - commission %.2f %s, vendor net %.2f %s",
			o.Code, commissionAmount, o.CurrencyCode, netAmount, o.CurrencyCode)
	}

	if len(completedOrders) > 0 {
		log.Printf("commission_reconciliation: processed %d completed order(s)", len(completedOrders))
	}
	return nil
}
