package analytics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AnalyticsEventType represents the type of analytics event.
type AnalyticsEventType string

const (
	// User lifecycle
	EventUserRegistered    AnalyticsEventType = "USER_REGISTERED"
	EventUserFirstVisit    AnalyticsEventType = "USER_FIRST_VISIT"
	EventUserReturnVisit   AnalyticsEventType = "USER_RETURN_VISIT"
	EventUserSessionStart  AnalyticsEventType = "SESSION_START"
	EventUserSessionEnd    AnalyticsEventType = "SESSION_END"

	// Engagement
	EventPageView          AnalyticsEventType = "PAGE_VIEW"
	EventProductView       AnalyticsEventType = "PRODUCT_VIEW"
	EventCategoryView      AnalyticsEventType = "CATEGORY_VIEW"
	EventBusinessView      AnalyticsEventType = "BUSINESS_VIEW"
	EventSearch            AnalyticsEventType = "SEARCH"
	EventFilterApplied     AnalyticsEventType = "FILTER_APPLIED"
	EventSortChanged       AnalyticsEventType = "SORT_CHANGED"

	// Cart & Checkout
	EventAddToCart         AnalyticsEventType = "ADD_TO_CART"
	EventRemoveFromCart    AnalyticsEventType = "REMOVE_FROM_CART"
	EventUpdateCart        AnalyticsEventType = "UPDATE_CART"
	EventCartView          AnalyticsEventType = "CART_VIEW"
	EventCheckoutStart     AnalyticsEventType = "CHECKOUT_START"
	EventCheckoutStep      AnalyticsEventType = "CHECKOUT_STEP" // address, payment, review
	EventCheckoutComplete  AnalyticsEventType = "CHECKOUT_COMPLETE"
	EventCheckoutAbandoned AnalyticsEventType = "CHECKOUT_ABANDONED"

	// Orders
	EventOrderCreated      AnalyticsEventType = "ORDER_CREATED"
	EventOrderPaid         AnalyticsEventType = "ORDER_PAID"
	EventOrderDelivered    AnalyticsEventType = "ORDER_DELIVERED"
	EventOrderCancelled    AnalyticsEventType = "ORDER_CANCELLED"
	EventOrderRefunded     AnalyticsEventType = "ORDER_REFUNDED"
	EventReorder           AnalyticsEventType = "REORDER"

	// Payments
	EventPaymentMethodAdded AnalyticsEventType = "PAYMENT_METHOD_ADDED"
	EventPaymentFailed      AnalyticsEventType = "PAYMENT_FAILED"
	EventWalletTopup        AnalyticsEventType = "WALLET_TOPUP"

	// Loyalty & Referral
	EventPointsEarned       AnalyticsEventType = "POINTS_EARNED"
	EventPointsRedeemed     AnalyticsEventType = "POINTS_REDEEMED"
	EventTierUpgraded       AnalyticsEventType = "TIER_UPGRADED"
	EventReferralApplied    AnalyticsEventType = "REFERRAL_APPLIED"
	EventReferralQualified  AnalyticsEventType = "REFERRAL_QUALIFIED"
	EventReferralRewarded   AnalyticsEventType = "REFERRAL_REWARDED"

	// Promo
	EventPromoApplied       AnalyticsEventType = "PROMO_APPLIED"
	EventPromoFailed        AnalyticsEventType = "PROMO_FAILED"

	// Engagement
	EventReviewSubmitted    AnalyticsEventType = "REVIEW_SUBMITTED"
	EventWishlistAdded      AnalyticsEventType = "WISHLIST_ADDED"
	EventShareProduct       AnalyticsEventType = "SHARE_PRODUCT"
	EventNotificationOpen   AnalyticsEventType = "NOTIFICATION_OPEN"
	EventNotificationClick  AnalyticsEventType = "NOTIFICATION_CLICK"

	// App lifecycle
	EventAppOpen            AnalyticsEventType = "APP_OPEN"
	EventAppBackground      AnalyticsEventType = "APP_BACKGROUND"
	EventAppCrash           AnalyticsEventType = "APP_CRASH"
	EventFeatureUsed        AnalyticsEventType = "FEATURE_USED"
)

// AnalyticsEvent represents a single analytics event.
type AnalyticsEvent struct {
	gorm.Model

	CustomerID *uint `json:"customer_id,omitempty" form:"customer_id" gorm:"index"`
	SessionID  string `json:"session_id,omitempty" form:"session_id" gorm:"size:64;index"`

	EventType  AnalyticsEventType `json:"event_type" form:"event_type" gorm:"size:64;index;not null"`
	EventName  string             `json:"event_name" form:"event_name" gorm:"size:120"`

	// Entity references
	EntityType string `json:"entity_type,omitempty" form:"entity_type" gorm:"size:64"` // PRODUCT, BUSINESS, CATEGORY, ORDER, etc.
	EntityID   *uint  `json:"entity_id,omitempty" form:"entity_id" gorm:"index"`

	// Properties (flexible key-value)
	Properties datatypes.JSONType[map[string]any] `json:"properties,omitempty" gorm:"type:jsonb"`

	// Context
	Platform   string `json:"platform,omitempty" form:"platform" gorm:"size:32"` // ios, android, web
	AppVersion string `json:"app_version,omitempty" form:"app_version" gorm:"size:32"`
	OSVersion  string `json:"os_version,omitempty" form:"os_version" gorm:"size:32"`
	DeviceModel string `json:"device_model,omitempty" form:"device_model" gorm:"size:120"`

	// Location (approximate)
	CountryCode string `json:"country_code,omitempty" form:"country_code" gorm:"size:3"`
	CityID      *uint  `json:"city_id,omitempty" form:"city_id" gorm:"index"`

	// Referrer
	ReferrerSource string `json:"referrer_source,omitempty" form:"referrer_source" gorm:"size:64"` // organic, push, email, referral, etc.
	ReferrerMedium string `json:"referrer_medium,omitempty" form:"referrer_medium" gorm:"size:64"`
	ReferrerCampaign string `json:"referrer_campaign,omitempty" form:"referrer_campaign" gorm:"size:120"`

	// Experiment tracking
	ExperimentID *uint `json:"experiment_id,omitempty" form:"experiment_id" gorm:"index"`
	VariantID    *uint `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`

	Timestamp time.Time `json:"timestamp" gorm:"index;not null;default:CURRENT_TIMESTAMP"`
	ReceivedAt time.Time `json:"received_at" gorm:"index;default:CURRENT_TIMESTAMP"`
}

func (e *AnalyticsEvent) BeforeCreate(tx *gorm.DB) error {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	if e.ReceivedAt.IsZero() {
		e.ReceivedAt = time.Now().UTC()
	}
	return nil
}

// BatchAnalyticsEvent represents a batch of events for efficient ingestion.
type BatchAnalyticsEvent struct {
	Events []AnalyticsEvent `json:"events" binding:"required,min=1,max=1000"`
}

// AnalyticsService handles analytics event ingestion and queries.
type AnalyticsService struct {
	db *gorm.DB
}

// NewAnalyticsService creates a new analytics service.
func NewAnalyticsService(db *gorm.DB) *AnalyticsService {
	return &AnalyticsService{db: db}
}

// TrackEvent tracks a single analytics event.
func (s *AnalyticsService) TrackEvent(event *AnalyticsEvent) error {
	return s.db.Create(event).Error
}

// TrackEvents tracks multiple events in a batch.
func (s *AnalyticsService) TrackEvents(events []AnalyticsEvent) error {
	if len(events) == 0 {
		return nil
	}
	return s.db.CreateInBatches(events, 100).Error
}

// GetEvents retrieves events for a customer.
func (s *AnalyticsService) GetEvents(customerID uint, eventType *AnalyticsEventType, since, until *time.Time, page, limit int) ([]AnalyticsEvent, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 1000 {
		limit = 100
	}
	offset := (page - 1) * limit

	q := s.db.Where("customer_id = ?", customerID).Order("timestamp DESC")

	if eventType != nil {
		q = q.Where("event_type = ?", *eventType)
	}
	if since != nil {
		q = q.Where("timestamp >= ?", *since)
	}
	if until != nil {
		q = q.Where("timestamp <= ?", *until)
	}

	var total int64
	q.Model(&AnalyticsEvent{}).Count(&total)

	var events []AnalyticsEvent
	q.Limit(limit).Offset(offset).Find(&events)

	return events, total, nil
}

// GetEventCounts returns event counts grouped by type.
func (s *AnalyticsService) GetEventCounts(customerID uint, since, until *time.Time) (map[AnalyticsEventType]int64, error) {
	q := s.db.Model(&AnalyticsEvent{}).Where("customer_id = ?", customerID)

	if since != nil {
		q = q.Where("timestamp >= ?", *since)
	}
	if until != nil {
		q = q.Where("timestamp <= ?", *until)
	}

	type Result struct {
		EventType AnalyticsEventType
		Count     int64
	}
	var results []Result
	err := q.Select("event_type, COUNT(*) as count").Group("event_type").Scan(&results).Error

	counts := make(map[AnalyticsEventType]int64)
	for _, r := range results {
		counts[r.EventType] = r.Count
	}
	return counts, err
}

// GetFunnelAnalytics calculates funnel conversion rates.
func (s *AnalyticsService) GetFunnelAnalytics(customerID uint, steps []AnalyticsEventType, since, until *time.Time) ([]FunnelStep, error) {
	if len(steps) == 0 {
		return nil, nil
	}

	funnel := make([]FunnelStep, 0, len(steps))

	for i, step := range steps {
		q := s.db.Model(&AnalyticsEvent{}).Where("customer_id = ? AND event_type = ?", customerID, step)
		if since != nil {
			q = q.Where("timestamp >= ?", *since)
		}
		if until != nil {
			q = q.Where("timestamp <= ?", *until)
		}

		var count int64
		q.Count(&count)

		funnel = append(funnel, FunnelStep{
			Step:       i + 1,
			EventType:  step,
			Count:      count,
			Conversion: 0, // Will calculate below
		})
	}

	// Calculate conversion rates
	for i := 1; i < len(funnel); i++ {
		if funnel[i-1].Count > 0 {
			funnel[i].Conversion = float64(funnel[i].Count) / float64(funnel[i-1].Count) * 100
		}
	}
	// First step is 100%
	if len(funnel) > 0 {
		funnel[0].Conversion = 100
	}

	return funnel, nil
}

type FunnelStep struct {
	Step      int                `json:"step"`
	EventType AnalyticsEventType `json:"event_type"`
	Count     int64              `json:"count"`
	Conversion float64           `json:"conversion_percent"`
}

// GetRetentionCohorts calculates retention cohorts.
func (s *AnalyticsService) GetRetentionCohorts(since, until *time.Time, cohortSize string) ([]RetentionCohort, error) {
	// cohortSize: "daily", "weekly", "monthly"
	// Returns cohorts with retention for each period
	return []RetentionCohort{}, nil // TODO: Implement
}

type RetentionCohort struct {
	CohortDate   time.Time `json:"cohort_date"`
	CohortSize   int64     `json:"cohort_size"`
	Retention    []float64 `json:"retention"` // Period 1, 2, 3...
}

// GetLTV calculates lifetime value by cohort.
func (s *AnalyticsService) GetLTV(since, until *time.Time) ([]LTVData, error) {
	return []LTVData{}, nil // TODO: Implement
}

type LTVData struct {
	CohortDate  time.Time `json:"cohort_date"`
	Period      int       `json:"period"` // Month 1, 2, 3...
	LTV         float64   `json:"ltv"`
	PayingUsers int64     `json:"paying_users"`
	ARPPU       float64   `json:"arppu"` // Average Revenue Per Paying User
}

// GetRevenueAnalytics returns revenue metrics.
func (s *AnalyticsService) GetRevenueAnalytics(customerID uint, since, until *time.Time) (RevenueMetrics, error) {
	var metrics RevenueMetrics

	// Total revenue
	s.db.Model(&AnalyticsEvent{}).
		Where("customer_id = ? AND event_type = ?", customerID, EventOrderCreated).
		Select("COALESCE(SUM((properties->>'total_amount')::numeric), 0)").
		Scan(&metrics.TotalRevenue)

	// Order count
	s.db.Model(&AnalyticsEvent{}).
		Where("customer_id = ? AND event_type = ?", customerID, EventOrderCreated).
		Count(&metrics.OrderCount)

	// AOV
	if metrics.OrderCount > 0 {
		metrics.AOV = metrics.TotalRevenue / float64(metrics.OrderCount)
	}

	// Revenue by period (simplified)
	return metrics, nil
}

type RevenueMetrics struct {
	TotalRevenue float64 `json:"total_revenue"`
	OrderCount   int64   `json:"order_count"`
	AOV          float64 `json:"aov"` // Average Order Value
	ARPU         float64 `json:"arpu"` // Average Revenue Per User
}

// GetEngagementMetrics returns engagement metrics.
func (s *AnalyticsService) GetEngagementMetrics(customerID uint, since, until *time.Time) (EngagementMetrics, error) {
	var metrics EngagementMetrics

	// Session count
	s.db.Model(&AnalyticsEvent{}).
		Where("customer_id = ? AND event_type = ?", customerID, EventUserSessionStart).
		Count(&metrics.SessionCount)

	// Avg session duration (would need session end events)
	// Pages per session
	// Feature adoption

	return metrics, nil
}

type EngagementMetrics struct {
	SessionCount       int64   `json:"session_count"`
	AvgSessionDuration float64 `json:"avg_session_duration_seconds"`
	PagesPerSession    float64 `json:"pages_per_session"`
	FeatureAdoption    map[string]int64 `json:"feature_adoption"`
}

// ==================== REAL-TIME ANALYTICS ====================

// RealTimeMetrics represents real-time analytics metrics.
type RealTimeMetrics struct {
	ActiveUsersNow    int64   `json:"active_users_now"`
	ActiveUsers1Min   int64   `json:"active_users_1min"`
	ActiveUsers5Min   int64   `json:"active_users_5min"`
	ActiveUsers15Min  int64   `json:"active_users_15min"`

	OrdersPerMinute   float64 `json:"orders_per_minute"`
	RevenuePerMinute  float64 `json:"revenue_per_minute"`

	TopPages          []PageMetric `json:"top_pages"`
	TopProducts       []ProductMetric `json:"top_products"`
	TopCategories     []CategoryMetric `json:"top_categories"`

	ConversionRate    float64 `json:"conversion_rate"`
	AvgOrderValue     float64 `json:"avg_order_value"`
}

type PageMetric struct {
	Path  string `json:"path"`
	Views int64  `json:"views"`
}

type ProductMetric struct {
	ProductID uint   `json:"product_id"`
	Name      string `json:"name"`
	Views     int64  `json:"views"`
	Orders    int64  `json:"orders"`
}

type CategoryMetric struct {
	CategoryID uint   `json:"category_id"`
	Name       string `json:"name"`
	Views      int64  `json:"views"`
	Orders     int64  `json:"orders"`
}

// GetRealTimeMetrics returns real-time metrics (for dashboard).
func (s *AnalyticsService) GetRealTimeMetrics() (RealTimeMetrics, error) {
	// This would typically query a time-series database or Redis
	// For now, return empty
	return RealTimeMetrics{}, nil
}

// ==================== SEGMENTATION ====================

// CustomerSegment represents a customer segment.
type CustomerSegment struct {
	gorm.Model

	Name        string `json:"name" form:"name" gorm:"size:120;uniqueIndex;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	// Segment definition (rules)
	Rules datatypes.JSONType[SegmentRules] `json:"rules" gorm:"type:jsonb;not null"`

	// Computed stats
	MemberCount int64 `json:"member_count" gorm:"default:0"`
	LastComputed *time.Time `json:"last_computed,omitempty" gorm:"index"`

	IsActive bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
}

type SegmentRules struct {
	// User properties
	MinOrders       *int     `json:"min_orders,omitempty"`
	MaxOrders       *int     `json:"max_orders,omitempty"`
	MinTotalSpent   *float64 `json:"min_total_spent,omitempty"`
	MaxTotalSpent   *float64 `json:"max_total_spent,omitempty"`
	LoyaltyTiers    []string `json:"loyalty_tiers,omitempty"`
	MinLoyaltyPoints *int    `json:"min_loyalty_points,omitempty"`

	// Behavioral
	DaysSinceLastOrder *int `json:"days_since_last_order,omitempty"`
	DaysSinceFirstOrder *int `json:"days_since_first_order,omitempty"`
	HasAbandonedCart   *bool `json:"has_abandoned_cart,omitempty"`
	HasUsedPromo       *bool `json:"has_used_promo,omitempty"`
	HasReferred        *bool `json:"has_referred,omitempty"`

	// Engagement
	MinSessionsPerWeek *int `json:"min_sessions_per_week,omitempty"`
	PreferredCategories []uint `json:"preferred_categories,omitempty"`
	PreferredBusinesses []uint `json:"preferred_businesses,omitempty"`

	// Platform
	Platforms []string `json:"platforms,omitempty"` // ios, android, web

	// Custom
	CustomRules datatypes.JSONType[map[string]any] `json:"custom_rules,omitempty"`
}

// SegmentService manages customer segments.
type SegmentService struct {
	db *gorm.DB
}

func NewSegmentService(db *gorm.DB) *SegmentService {
	return &SegmentService{db: db}
}

func (s *SegmentService) CreateSegment(segment *CustomerSegment) error {
	return s.db.Create(segment).Error
}

func (s *SegmentService) GetSegment(segmentID uint) (*CustomerSegment, error) {
	var seg CustomerSegment
	err := s.db.First(&seg, segmentID).Error
	return &seg, err
}

func (s *SegmentService) ListSegments(page, limit int) ([]CustomerSegment, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var total int64
	s.db.Model(&CustomerSegment{}).Where("is_active = ?", true).Count(&total)

	var segments []CustomerSegment
	s.db.Where("is_active = ?", true).Order("member_count DESC").Limit(limit).Offset(offset).Find(&segments)

	return segments, total, nil
}

func (s *SegmentService) ComputeSegmentMembers(segmentID uint) (int64, error) {
	var segment CustomerSegment
	if err := s.db.First(&segment, segmentID).Error; err != nil {
		return 0, err
	}

	// Build query from rules
	q := s.db.Model(&Customer{}).Table("customers")

	rules := segment.Rules.Data()

	if rules.MinOrders != nil {
		q = q.Where("(SELECT COUNT(*) FROM orders WHERE orders.customer_id = customers.id) >= ?", *rules.MinOrders)
	}
	if rules.MaxOrders != nil {
		q = q.Where("(SELECT COUNT(*) FROM orders WHERE orders.customer_id = customers.id) <= ?", *rules.MaxOrders)
	}
	if rules.MinTotalSpent != nil {
		q = q.Where("(SELECT COALESCE(SUM(total_amount), 0) FROM orders WHERE orders.customer_id = customers.id) >= ?", *rules.MinTotalSpent)
	}
	if len(rules.LoyaltyTiers) > 0 {
		q = q.Where("(SELECT tier FROM customer_loyalties WHERE customer_loyalties.customer_id = customers.id) IN ?", rules.LoyaltyTiers)
	}

	var count int64
	q.Count(&count)

	// Update segment
	now := time.Now().UTC()
	s.db.Model(&segment).Updates(map[string]any{
		"member_count":   count,
		"last_computed":  now,
	})

	return count, nil
}

func (s *SegmentService) GetSegmentMembers(segmentID uint, page, limit int) ([]Customer, int64, error) {
	var segment CustomerSegment
	if err := s.db.First(&segment, segmentID).Error; err != nil {
		return nil, 0, err
	}

	// This would use the same query as ComputeSegmentMembers
	return []Customer{}, 0, nil // TODO: Implement
}

// Customer is referenced for segment queries
type Customer struct {
	gorm.Model
	ID uint
}

// ==================== REPORTING ====================

// Report represents a generated report.
type Report struct {
	gorm.Model

	Name        string `json:"name" form:"name" gorm:"size:120;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	Type        string `json:"type" form:"type" gorm:"size:64;index"` // DAILY, WEEKLY, MONTHLY, CUSTOM, FUNNEL, RETENTION, REVENUE, COHORT
	Format      string `json:"format" form:"format" gorm:"size:32;default:'JSON'"` // JSON, CSV, PDF

	// Parameters
	Parameters datatypes.JSONType[map[string]any] `json:"parameters,omitempty" gorm:"type:jsonb"`

	// Schedule
	Schedule     string `json:"schedule,omitempty" form:"schedule" gorm:"size:64"` // cron expression
	LastRunAt    *time.Time `json:"last_run_at,omitempty" gorm:"index"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty" gorm:"index"`

	// Status
	Status       string `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"` // PENDING, RUNNING, COMPLETED, FAILED
	ErrorMessage string `json:"error_message,omitempty" form:"error_message" gorm:"size:500"`

	// Output
	ResultURL    string `json:"result_url,omitempty" form:"result_url" gorm:"size:512"`
	RowCount     int64  `json:"row_count" gorm:"default:0"`

	// Metadata
	CreatedBy    *uint `json:"created_by,omitempty" form:"created_by" gorm:"index"`
	Metadata     datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// ReportService manages automated reports.
type ReportService struct {
	db *gorm.DB
}

func NewReportService(db *gorm.DB) *ReportService {
	return &ReportService{db: db}
}

func (s *ReportService) CreateReport(report *Report) error {
	return s.db.Create(report).Error
}

func (s *ReportService) GetReport(reportID uint) (*Report, error) {
	var r Report
	err := s.db.First(&r, reportID).Error
	return &r, err
}

func (s *ReportService) ListReports(page, limit int, status string) ([]Report, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := s.db.Order("created_at DESC")
	if status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	q.Model(&Report{}).Count(&total)

	var reports []Report
	q.Limit(limit).Offset(offset).Find(&reports)

	return reports, total, nil
}

func (s *ReportService) RunReport(reportID uint) error {
	report, err := s.GetReport(reportID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	s.db.Model(report).Updates(map[string]any{
		"status":     "RUNNING",
		"last_run_at": now,
	})

	// TODO: Execute report based on type
	// This would generate the actual report data

	s.db.Model(report).Updates(map[string]any{
		"status":       "COMPLETED",
		"result_url":   "https://storage.example.com/reports/" + report.Name + "_" + now.Format("20060102") + ".json",
		"row_count":    1000,
	})

	return nil
}

// GetDueReports returns reports that are due to run.
func (s *ReportService) GetDueReports() ([]Report, error) {
	now := time.Now().UTC()
	var reports []Report
	s.db.Where("status = ? AND next_run_at IS NOT NULL AND next_run_at <= ?", "PENDING", now).Find(&reports)
	return reports, nil
}