package database

import (
	"caravan/shared/pkg/models/ads"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/system"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/observability"
	"context"
	"errors"
	"log"
	"regexp"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var safeIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Rollback releases a transaction. It is safe after Commit and after an
// earlier Rollback. When deferred, it also re-raises a panic so the HTTP
// recovery middleware can answer without leaving the transaction open.
func Rollback(tx *gorm.DB) {
	if tx != nil {
		_ = tx.Rollback().Error
	}
	if recovered := recover(); recovered != nil {
		panic(recovered)
	}
}

// DB is the global database connection instance.
var DB *gorm.DB

// Connect initialises the PostgreSQL connection and runs AutoMigrate.
// Credentials come from the process environment. A refused or timed-out
// database stops the process before it accepts traffic.
func Connect() {
	cfg, err := ConfigFromEnv()
	if err != nil {
		log.Fatalf("database configuration: %s", observability.Redact(err.Error()))
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.ConnectTimeout)
	defer cancel()
	db, err := Open(ctx, cfg)
	if err != nil {
		log.Fatalf("database unavailable: %s", observability.Redact(err.Error()))
	}
	DB = db
	log.Printf("database connection established (dbname=%s user=%s)", cfg.Name, cfg.User)
	runMigrations()
}

// runMigrations auto-migrates all models.
func runMigrations() {
	// Existing delivery_call rows need UUIDs before AutoMigrate can create the
	// unique code index. New databases do not have the table yet and skip this.
	if err := prepareDeliveryCallCodeMigration(); err != nil {
		log.Fatalf("delivery_agent call pre-migration failed: %v", err)
	}

	err := DB.AutoMigrate(
		// Location & Currencies
		&location.Currency{},
		&location.CurrencyRate{},
		&location.CurrencyRateHistory{},
		&location.Country{},
		&location.State{},
		&location.City{},
		&location.District{},
		&location.Village{},
		&location.Street{},
		&location.Location{},

		// Users & Staff
		&users.Admin{},
		&users.Permission{},
		&users.AdminPermission{},
		&users.BusinessCategory{},
		&users.BusinessType{},
		&users.BusinessAccount{},
		&users.APIKey{},
		&users.BusinessBranch{},
		&users.BusinessEmployee{},
		&users.EmployeeShift{},
		&users.EmployeeBreak{},
		&users.EmployeeDevice{},
		&users.EmployeeOfflineEvent{},
		&users.DiningTable{},
		&users.KitchenStation{},
		&users.CashDrawerSession{},
		&users.CashDrawerEvent{},
		&users.OperatorCallback{},
		&users.ManagerApproval{},
		&users.LoyaltyProgram{},
		&users.PreferredLogistics{},
		&users.SupportTicketReply{},
		&users.PayrollRun{},
		&users.PayrollItem{},
		&users.MerchantBroadcast{},
		&users.B2BCartItem{},
		&users.B2BRFQ{},
		&users.B2BOffer{},
		&users.Customer{},
		&users.DeliveryAgent{},
		&users.UserAddress{},
		&users.CustomerDevice{},
		&users.FamilyMember{},
		&users.SharedAddress{},

		// Products & Dynamic Attributes
		&products.ProductType{},
		&products.ProductCategory{},
		&products.ProductAttribute{},
		&products.Brand{},
		&products.Product{},
		&products.ProductVariant{},

		// Orders
		&orders.Order{},
		&orders.OrderItem{},
		&orders.OrderStatusHistory{},
		&orders.RecentlyViewed{},
		&orders.SearchHistory{},
		&orders.ProductAlert{},
		&orders.RecurringList{},
		&orders.RecurringListItem{},
		&orders.SavedRoute{},
		&orders.DeliveryStop{},
		&orders.OrderClaim{},
		&orders.CustomerReport{},

		// Delivery
		&delivery.DeliveryZone{},
		&delivery.DeliveryAgentZone{},
		&delivery.BusinessDeliveryZone{},
		&delivery.DeliveryRate{},
		&delivery.DeliveryCall{},
		&delivery.DeliveryAgentEarnings{},
		&delivery.DeliveryAgentPayout{},
		&delivery.DeliveryTrackingPoint{},

		// Subscriptions & Billing
		&subscriptions.SubscriptionPlan{},
		&subscriptions.BusinessSubscription{},
		&subscriptions.SubscriptionInvoice{},
		&subscriptions.DeliveryAgentSubscriptionPlan{},
		&subscriptions.DeliveryAgentSubscription{},
		&subscriptions.DeliveryAgentSubscriptionInvoice{},

		// Advertisements
		&ads.AdPlacement{},
		&ads.Advertisement{},
		&ads.AdInteraction{},

		// Notifications & Reviews
		&notifications.Notification{},
		&notifications.NotificationPreference{},
		&feedback.Review{},
		&feedback.PlatformFeedback{},

		// Vendor / Seller panel
		&vendors.VendorApplication{},
		&vendors.VendorDocument{},
		&vendors.VendorEarning{},
		&vendors.VendorPayout{},
		&vendors.VendorCoupon{},
		&vendors.VendorSettings{},
		&vendors.VendorStaffRole{},
		&vendors.ReturnRequest{},

		// B2B
		&finance.B2BCreditAgreement{},

		// System & Audit
		&system.ActivityLog{},
		&system.ActiveOTP{},
		&system.TermsAndCondition{},
	)
	if err != nil {
		log.Fatalf("auto-migration failed: %v", err)
	}
	log.Println("auto-migration completed successfully")

	if err := ensurePricingMatrixUniqueIndex(); err != nil {
		log.Fatalf("pricing matrix unique index failed: %v", err)
	}

	if err := backfillDeliveryCallCompatibility(); err != nil {
		log.Fatalf("delivery_agent call compatibility migration failed: %v", err)
	}
	if err := backfillFeedbackCommsCompatibility(); err != nil {
		log.Fatalf("feedback compatibility migration failed: %v", err)
	}
	if err := ensureDefaultCurrency(); err != nil {
		log.Fatalf("default currency failed: %v", err)
	}

	if err := ensureBusinessAccountLoginIndex(); err != nil {
		log.Printf("business accounts login index migration note: %v", err)
	}

	if err := SeedPermissions(DB); err != nil {
		log.Fatalf("permission seeder failed: %v", err)
	}
	if err := SeedDefaultSuperAdmin(DB); err != nil {
		log.Fatalf("default super_admin seeder failed: %v", err)
	}
}

// ensureBusinessAccountLoginIndex replaces any unconditional idx_business_accounts_login index
// with a partial unique index where deleted_at IS NULL, so soft-deleted accounts do not block
// re-registration with the same login/phone.
func ensureBusinessAccountLoginIndex() error {
	if !DB.Migrator().HasTable("business_accounts") {
		return nil
	}
	_ = DB.Exec(`DROP INDEX IF EXISTS idx_business_accounts_login`).Error
	return DB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_business_accounts_login
		ON business_accounts (LOWER(TRIM(login)))
		WHERE deleted_at IS NULL
	`).Error
}

// ensureDefaultCurrency inserts TMT when the currencies table has no row for it.
// Products, ads, and delivery_agent categories reference this code.
func ensureDefaultCurrency() error {
	var item location.Currency
	err := DB.Unscoped().Where("code = ?", "TMT").First(&item).Error
	if err == nil {
		if item.DeletedAt.Valid {
			return DB.Unscoped().Model(&item).Update("deleted_at", nil).Error
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	item = location.Currency{
		Code:          "TMT",
		Name:          "Türkmen manaty",
		Symbol:        "TMT",
		DecimalPlaces: 2,
		IsActive:      true,
	}
	return DB.Create(&item).Error
}

// ensureDefaultCorsOrigins populates cors_origins if empty.

// ensurePricingMatrixUniqueIndex treats NULL store_id as 0 so system routes stay unique.
// Older deployments created zone_pricing_matrices; current models do not.
func ensurePricingMatrixUniqueIndex() error {
	if !DB.Migrator().HasTable("zone_pricing_matrices") {
		return nil
	}
	return DB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS uk_pricing_matrix_route_coalesce
		ON zone_pricing_matrices (COALESCE(store_id, 0), origin_key, dest_key)
		WHERE deleted_at IS NULL
	`).Error
}

func prepareDeliveryCallCodeMigration() error {
	migrator := DB.Migrator()
	if !migrator.HasTable(&delivery.DeliveryCall{}) {
		return nil
	}
	if !migrator.HasColumn(&delivery.DeliveryCall{}, "Code") {
		if err := migrator.AddColumn(&delivery.DeliveryCall{}, "Code"); err != nil {
			return err
		}
	}

	var ids []uint
	if err := DB.Model(&delivery.DeliveryCall{}).
		Where("code IS NULL OR code = ''").
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := DB.Model(&delivery.DeliveryCall{}).
			Where("id = ?", id).
			UpdateColumn("code", uuid.NewString()).Error; err != nil {
			return err
		}
	}
	return nil
}

// backfillDeliveryCallCompatibility is idempotent and keeps old deployments
// readable while clients transition to the canonical vendor/call contract.
func backfillDeliveryCallCompatibility() error {
	steps := []struct {
		table   string
		columns []string
		sql     string
	}{
		{"delivery_calls", []string{"vendor_id", "business_id"},
			`UPDATE delivery_calls SET vendor_id = business_id
			 WHERE vendor_id IS NULL AND business_id IS NOT NULL AND business_id <> 0`},
		{"delivery_calls", []string{"driver_id", "delivery_agent_id"},
			`UPDATE delivery_calls SET driver_id = delivery_agent_id
			 WHERE driver_id IS NULL AND delivery_agent_id IS NOT NULL`},
		{"delivery_calls", []string{"est_earnings", "price"},
			`UPDATE delivery_calls SET est_earnings = price
			 WHERE est_earnings = 0 AND price > 0`},
		{"delivery_calls", []string{"dest_latitude", "dropoff_latitude"},
			`UPDATE delivery_calls SET dest_latitude = dropoff_latitude
			 WHERE dest_latitude = 0 AND dropoff_latitude <> 0`},
		{"delivery_calls", []string{"dest_longitude", "dropoff_longitude"},
			`UPDATE delivery_calls SET dest_longitude = dropoff_longitude
			 WHERE dest_longitude = 0 AND dropoff_longitude <> 0`},
		{"delivery_calls", []string{"dest_address", "dropoff_address"},
			`UPDATE delivery_calls SET dest_address = dropoff_address
			 WHERE (dest_address IS NULL OR dest_address = '') AND dropoff_address <> ''`},
		{"delivery_calls", []string{"status"},
			`UPDATE delivery_calls SET status = 'available' WHERE status = 'pending' OR status = ''`},
		{"delivery_calls", []string{"status"},
			`UPDATE delivery_calls SET status = 'active' WHERE status = 'accepted'`},
	}
	for _, step := range steps {
		if err := execIfColumns(step.table, step.columns, step.sql); err != nil {
			return err
		}
	}
	return nil
}

func backfillFeedbackCommsCompatibility() error {
	steps := []struct {
		table   string
		columns []string
		sql     string
	}{
		{"reviews", []string{"is_approved", "status"},
			`UPDATE reviews SET is_approved = CASE WHEN status = 'approved' THEN TRUE ELSE FALSE END`},
		{"notifications", []string{"is_sent", "sent_at", "created_at", "status"},
			`UPDATE notifications SET is_sent = TRUE, sent_at = COALESCE(sent_at, created_at)
			 WHERE status IN ('sent', 'dispatched')`},
		{"notifications", []string{"metadata"},
			`UPDATE notifications SET metadata = '{}' WHERE metadata IS NULL`},
		{"system_policies", []string{"markdown_content", "html_content"},
			`UPDATE system_policies SET markdown_content = html_content
			 WHERE markdown_content IS NULL OR markdown_content = ''`},
	}
	for _, step := range steps {
		if err := execIfColumns(step.table, step.columns, step.sql); err != nil {
			return err
		}
	}
	return nil
}

// execIfColumns runs statement only when every listed column exists.
// Fresh databases skip legacy backfills whose source columns were removed.
func execIfColumns(table string, columns []string, statement string) error {
	var found int64
	if err := DB.Raw(`
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = CURRENT_SCHEMA()
		  AND table_name = ?
		  AND column_name IN ?
	`, table, columns).Scan(&found).Error; err != nil {
		return err
	}
	if found != int64(len(columns)) {
		return nil
	}
	return DB.Exec(statement).Error
}
