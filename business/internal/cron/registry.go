package cron

import (
	"gorm.io/gorm"
)

// RegisterAllJobs registers all cron jobs with the manager.
func RegisterAllJobs(m *Manager, db *gorm.DB) {
	// High priority - financial
	m.Register(JobSubscriptionExpiry)
	m.Register(JobInvoiceGenerator)
	m.Register(JobEarningsSettlement)
	m.Register(JobPayoutProcessor)
	m.Register(JobCommissionReconciliation)

	// High priority - order lifecycle
	m.Register(JobOrderAutoComplete)
	m.Register(JobOrderAutoCancel)

	// High priority - market/store inventory
	m.Register(JobExpiryCheck)
	m.Register(JobReorderAlerts)

	// Medium priority - delivery
	m.Register(JobDeliveryCallTimeout)

	// Medium priority - inventory & alerts
	m.Register(JobLowStockAlerts)

	// Low priority - maintenance
	m.Register(JobOTPTokenCleanup)
	m.Register(JobUploadQuotaReset)
	m.Register(JobReviewAutoApprove)
	m.Register(JobVacationModeCheck)
	m.Register(JobNotificationCleanup)
	m.Register(JobCurrencyRateRefresh)
	m.Register(JobBusinessSuspension)
	m.Register(JobDeliveryAgentShift)
}
