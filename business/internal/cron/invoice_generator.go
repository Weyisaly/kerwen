package cron

import (
	"caravan/shared/pkg/models/subscriptions"
	"log"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// JobInvoiceGenerator creates monthly invoices for active subscriptions.
var JobInvoiceGenerator = &Job{
	Name:     "invoice_generator",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runInvoiceGenerator,
}

func runInvoiceGenerator(db *gorm.DB) error {
	now := time.Now().UTC()

	// Only generate invoices on the 1st of each month
	if now.Day() != 1 {
		return nil
	}

	// Find active subscriptions
	var subs []subscriptions.BusinessSubscription
	if err := db.Where("status = ?", subscriptions.StatusActive).
		Find(&subs).Error; err != nil {
		return err
	}

	for i := range subs {
		s := &subs[i]

		var plan subscriptions.SubscriptionPlan
		if err := db.First(&plan, s.PlanID).Error; err != nil {
			log.Printf("invoice_generator: plan not found for subscription %d", s.ID)
			continue
		}

		// Check if invoice already exists for this period
		var existing int64
		db.Model(&subscriptions.SubscriptionInvoice{}).
			Where("subscription_id = ? AND billing_period_start >= ?",
				s.ID, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)).
			Count(&existing)
		if existing > 0 {
			continue
		}

		tx := db.Begin()

		dueDate := now.AddDate(0, 0, 7) // 7 days to pay
		periodEnd := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)

		invoice := subscriptions.SubscriptionInvoice{
			BusinessID:         s.BusinessID,
			SubscriptionID:     s.ID,
			PlanID:             plan.ID,
			Amount:             plan.Price,
			CurrencyCode:       plan.CurrencyCode,
			Status:             subscriptions.InvoicePending,
			PaymentMethod:      "",
			TransactionID:      "",
			PaidAt:             nil,
			DueDate:            dueDate,
			BillingPeriodStart: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC),
			BillingPeriodEnd:   periodEnd,
			Notes:              "Monthly subscription billing",
		}

		if err := tx.Create(&invoice).Error; err != nil {
			tx.Rollback()
			log.Printf("invoice_generator: failed to create invoice for subscription %d: %v", s.ID, err)
			continue
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("invoice_generator: commit failed for subscription %d: %v", s.ID, err)
			continue
		}

		log.Printf("invoice_generator: created invoice %s for subscription %d (amount %.2f %s)",
			invoice.InvoiceNumber, s.ID, plan.Price, plan.CurrencyCode)
	}

	return nil
}

var _ = datatypes.JSONType[map[string]any]{}
