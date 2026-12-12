package logistics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AnalyticsPeriod defines the period for analytics aggregation.
type AnalyticsPeriod string

const (
	AnalyticsPeriodHourly  AnalyticsPeriod = "HOURLY"
	AnalyticsPeriodDaily   AnalyticsPeriod = "DAILY"
	AnalyticsPeriodWeekly  AnalyticsPeriod = "WEEKLY"
	AnalyticsPeriodMonthly AnalyticsPeriod = "MONTHLY"
	AnalyticsPeriodYearly  AnalyticsPeriod = "YEARLY"
)

// AnalyticsMetric defines the type of metric being tracked.
type AnalyticsMetric string

const (
	// Delivery metrics
	MetricDeliveriesTotal     AnalyticsMetric = "DELIVERIES_TOTAL"
	MetricDeliveriesCompleted AnalyticsMetric = "DELIVERIES_COMPLETED"
	MetricDeliveriesFailed    AnalyticsMetric = "DELIVERIES_FAILED"
	MetricDeliveriesCancelled AnalyticsMetric = "DELIVERIES_CANCELLED"

	// Financial metrics
	MetricRevenueTotal       AnalyticsMetric = "REVENUE_TOTAL"
	MetricRevenuePerDelivery AnalyticsMetric = "REVENUE_PER_DELIVERY"
	MetricCommissionTotal    AnalyticsMetric = "COMMISSION_TOTAL"
	MetricNetEarnings        AnalyticsMetric = "NET_EARNINGS"

	// Operational metrics
	MetricAvgDeliveryTime    AnalyticsMetric = "AVG_DELIVERY_TIME"
	MetricAvgDistance        AnalyticsMetric = "AVG_DISTANCE"
	MetricAvgResponseTime    AnalyticsMetric = "AVG_RESPONSE_TIME"
	MetricVehicleUtilization AnalyticsMetric = "VEHICLE_UTILIZATION"
	MetricDriverUtilization  AnalyticsMetric = "DRIVER_UTILIZATION"
	MetricZoneCoverage       AnalyticsMetric = "ZONE_COVERAGE"

	// Customer metrics
	MetricCustomerRetention    AnalyticsMetric = "CUSTOMER_RETENTION"
	MetricNewCustomers         AnalyticsMetric = "NEW_CUSTOMERS"
	MetricCustomerSatisfaction AnalyticsMetric = "CUSTOMER_SATISFACTION"
	MetricRepeatOrderRate      AnalyticsMetric = "REPEAT_ORDER_RATE"

	// Fleet metrics
	MetricFleetSize       AnalyticsMetric = "FLEET_SIZE"
	MetricActiveVehicles  AnalyticsMetric = "ACTIVE_VEHICLES"
	MetricMaintenanceCost AnalyticsMetric = "MAINTENANCE_COST"
	MetricFuelEfficiency  AnalyticsMetric = "FUEL_EFFICIENCY"
)

// AnalyticsSnapshot represents a point-in-time analytics snapshot for a business.
type AnalyticsSnapshot struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Period      AnalyticsPeriod `json:"period" form:"period" gorm:"size:24;not null;index"`
	PeriodStart time.Time       `json:"period_start" form:"period_start" gorm:"index;not null"`
	PeriodEnd   time.Time       `json:"period_end" form:"period_end" gorm:"index;not null"`

	// Dimensions for segmentation
	ZoneID     *uint `json:"zone_id,omitempty" form:"zone_id" gorm:"index"`
	DriverID   *uint `json:"driver_id,omitempty" form:"driver_id" gorm:"index"`
	VehicleID  *uint `json:"vehicle_id,omitempty" form:"vehicle_id" gorm:"index"`
	CustomerID *uint `json:"customer_id,omitempty" form:"customer_id" gorm:"index"`

	// Core metrics (stored as JSON for flexibility)
	Metrics datatypes.JSONType[map[AnalyticsMetric]float64] `json:"metrics" gorm:"type:jsonb"`

	// Additional computed fields
	TotalOrders     int64   `json:"total_orders" gorm:"default:0"`
	CompletedOrders int64   `json:"completed_orders" gorm:"default:0"`
	FailedOrders    int64   `json:"failed_orders" gorm:"default:0"`
	TotalRevenue    float64 `json:"total_revenue" gorm:"type:decimal(14,2);default:0"`
	TotalCommission float64 `json:"total_commission" gorm:"type:decimal(14,2);default:0"`
	NetRevenue      float64 `json:"net_revenue" gorm:"type:decimal(14,2);default:0"`

	AvgDeliveryTimeMin float64 `json:"avg_delivery_time_min" gorm:"type:decimal(8,2);default:0"`
	AvgDistanceKm      float64 `json:"avg_distance_km" gorm:"type:decimal(8,2);default:0"`
	AvgOrderValue      float64 `json:"avg_order_value" gorm:"type:decimal(14,2);default:0"`

	UniqueCustomers int64 `json:"unique_customers" gorm:"default:0"`
	NewCustomers    int64 `json:"new_customers" gorm:"default:0"`
	RepeatCustomers int64 `json:"repeat_customers" gorm:"default:0"`

	ActiveDrivers  int64 `json:"active_drivers" gorm:"default:0"`
	ActiveVehicles int64 `json:"active_vehicles" gorm:"default:0"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Zone     *interface{} `json:"-" gorm:"foreignKey:ZoneID;references:ID"`
	Driver   *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Vehicle  *interface{} `json:"-" gorm:"foreignKey:VehicleID;references:ID"`
	Customer *interface{} `json:"-" gorm:"foreignKey:CustomerID;references:ID"`
}

// TableName returns the table name.
func (AnalyticsSnapshot) TableName() string {
	return "analytics_snapshots"
}

// GetMetric returns a metric value by name.
func (s *AnalyticsSnapshot) GetMetric(metric AnalyticsMetric) float64 {
	data := s.Metrics.Data()
	if data == nil {
		return 0
	}
	if v, ok := data[metric]; ok {
		return v
	}
	return 0
}

// SetMetric sets a metric value.
func (s *AnalyticsSnapshot) SetMetric(metric AnalyticsMetric, value float64) {
	data := s.Metrics.Data()
	if data == nil {
		data = make(map[AnalyticsMetric]float64)
	}
	data[metric] = value
	s.Metrics = datatypes.NewJSONType(data)
}

// CompletionRate returns the delivery completion rate percentage.
func (s *AnalyticsSnapshot) CompletionRate() float64 {
	if s.TotalOrders == 0 {
		return 0
	}
	return float64(s.CompletedOrders) / float64(s.TotalOrders) * 100
}

// FailureRate returns the delivery failure rate percentage.
func (s *AnalyticsSnapshot) FailureRate() float64 {
	if s.TotalOrders == 0 {
		return 0
	}
	return float64(s.FailedOrders) / float64(s.TotalOrders) * 100
}

// NetMargin returns the net profit margin percentage.
func (s *AnalyticsSnapshot) NetMargin() float64 {
	if s.TotalRevenue == 0 {
		return 0
	}
	return s.NetRevenue / s.TotalRevenue * 100
}

// CustomerRetentionRate returns the customer retention rate.
func (s *AnalyticsSnapshot) CustomerRetentionRate() float64 {
	if s.UniqueCustomers == 0 {
		return 0
	}
	return float64(s.RepeatCustomers) / float64(s.UniqueCustomers) * 100
}

// ---------------------------------------------------------------
// AnalyticsReport represents a generated analytical report.
// ---------------------------------------------------------------

type ReportStatus string

const (
	ReportStatusPending   ReportStatus = "PENDING"
	ReportStatusRunning   ReportStatus = "RUNNING"
	ReportStatusCompleted ReportStatus = "COMPLETED"
	ReportStatusFailed    ReportStatus = "FAILED"
)

type ReportFormat string

const (
	ReportFormatJSON  ReportFormat = "JSON"
	ReportFormatCSV   ReportFormat = "CSV"
	ReportFormatPDF   ReportFormat = "PDF"
	ReportFormatExcel ReportFormat = "EXCEL"
)

type AnalyticsReport struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:120;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	ReportType string       `json:"report_type" form:"report_type" gorm:"size:64;not null;index"` // PERFORMANCE, FINANCIAL, OPERATIONAL, CUSTOMER, FLEET
	Status     ReportStatus `json:"status" form:"status" gorm:"size:24;default:'PENDING';index"`

	// Parameters
	PeriodStart time.Time                             `json:"period_start" form:"period_start" gorm:"index;not null"`
	PeriodEnd   time.Time                             `json:"period_end" form:"period_end" gorm:"index;not null"`
	Dimensions  datatypes.JSONType[[]string]          `json:"dimensions,omitempty" gorm:"type:jsonb"` // zone, driver, vehicle, customer, hour, day
	Metrics     datatypes.JSONType[[]AnalyticsMetric] `json:"metrics,omitempty" gorm:"type:jsonb"`
	Filters     datatypes.JSONType[map[string]any]    `json:"filters,omitempty" gorm:"type:jsonb"`

	// Output
	Format  ReportFormat `json:"format" form:"format" gorm:"size:16;default:'JSON'"`
	FileURL string       `json:"file_url,omitempty" form:"file_url" gorm:"size:500"`

	// Execution info
	StartedAt    *time.Time `json:"started_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	ErrorMessage string     `json:"error_message,omitempty" gorm:"size:500"`

	// Schedule (for recurring reports)
	IsRecurring  bool       `json:"is_recurring" gorm:"default:false"`
	CronSchedule string     `json:"cron_schedule,omitempty" form:"cron_schedule" gorm:"size:128"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty" gorm:"index"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Business *interface{} `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
}

// TableName returns the table name.
func (AnalyticsReport) TableName() string {
	return "analytics_reports"
}

// IsCompleted checks if report generation is complete.
func (r *AnalyticsReport) IsCompleted() bool {
	return r.Status == ReportStatusCompleted || r.Status == ReportStatusFailed
}

// ---------------------------------------------------------------
// ForecastModel represents a machine learning forecast model.
// ---------------------------------------------------------------

type ForecastType string

const (
	ForecastTypeDemand       ForecastType = "DEMAND"        // Order volume forecast
	ForecastTypeDeliveryTime ForecastType = "DELIVERY_TIME" // ETA prediction
	ForecastTypeRevenue      ForecastType = "REVENUE"       // Revenue forecast
	ForecastTypeDriverNeed   ForecastType = "DRIVER_NEED"   // Driver staffing forecast
	ForecastTypeVehicleNeed  ForecastType = "VEHICLE_NEED"  // Fleet sizing forecast
)

type ModelStatus string

const (
	ModelStatusTraining   ModelStatus = "TRAINING"
	ModelStatusReady      ModelStatus = "READY"
	ModelStatusDeployed   ModelStatus = "DEPLOYED"
	ModelStatusDeprecated ModelStatus = "DEPRECATED"
	ModelStatusFailed     ModelStatus = "FAILED"
)

type ForecastModel struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:120;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	Type   ForecastType `json:"type" form:"type" gorm:"size:32;not null;index"`
	Status ModelStatus  `json:"status" form:"status" gorm:"size:24;default:'TRAINING';index"`

	// Model configuration
	Algorithm string `json:"algorithm" form:"algorithm" gorm:"size:64"` // XGBOOST, LIGHTGBM, PROPHET, ARIMA, LSTM
	Framework string `json:"framework" form:"framework" gorm:"size:64"` // SKLEARN, TENSORFLOW, PYTORCH, CUSTOM

	// Training parameters
	TrainingWindowDays int    `json:"training_window_days" gorm:"default:90"`
	HorizonDays        int    `json:"horizon_days" gorm:"default:7"`                     // Forecast horizon
	RetrainFrequency   string `json:"retrain_frequency" gorm:"size:32;default:'WEEKLY'"` // DAILY, WEEKLY, MONTHLY

	// Features configuration
	Features datatypes.JSONType[[]string] `json:"features" gorm:"type:jsonb"`          // Feature names
	Target   string                       `json:"target" form:"target" gorm:"size:64"` // Target variable name

	// Performance metrics
	TrainMAE  float64 `json:"train_mae" gorm:"type:decimal(10,4);default:0"`
	TrainRMSE float64 `json:"train_rmse" gorm:"type:decimal(10,4);default:0"`
	TrainMAPE float64 `json:"train_mape" gorm:"type:decimal(8,4);default:0"`
	ValMAE    float64 `json:"val_mae" gorm:"type:decimal(10,4);default:0"`
	ValRMSE   float64 `json:"val_rmse" gorm:"type:decimal(10,4);default:0"`
	ValMAPE   float64 `json:"val_mape" gorm:"type:decimal(8,4);default:0"`

	// Model artifacts
	ModelPath string `json:"model_path,omitempty" gorm:"size:500"` // S3/GCS path to model artifact
	Version   string `json:"version" gorm:"size:32;default:'v1'"`

	// Deployment
	DeployedAt      *time.Time `json:"deployed_at,omitempty"`
	LastPredictedAt *time.Time `json:"last_predicted_at,omitempty"`
	PredictionCount int64      `json:"prediction_count" gorm:"default:0"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Business *interface{} `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
}

// TableName returns the table name.
func (ForecastModel) TableName() string {
	return "forecast_models"
}

// IsReady checks if model is ready for predictions.
func (m *ForecastModel) IsReady() bool {
	return m.Status == ModelStatusReady || m.Status == ModelStatusDeployed
}

// ---------------------------------------------------------------
// ForecastPrediction represents a single forecast prediction.
// ---------------------------------------------------------------

type ForecastPrediction struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`
	ModelID    uint `json:"model_id" form:"model_id" gorm:"index;not null"`

	// Prediction context
	EntityType string `json:"entity_type" gorm:"size:32;index"` // ZONE, DRIVER, VEHICLE, BUSINESS, GLOBAL
	EntityID   *uint  `json:"entity_id,omitempty" gorm:"index"`

	// Time context
	PredictionDate  time.Time `json:"prediction_date" gorm:"index;not null"` // Date for which prediction is made
	ForecastHorizon int       `json:"forecast_horizon" gorm:"default:1"`     // Days ahead

	// Prediction values
	PredictedValue  float64 `json:"predicted_value" gorm:"type:decimal(14,4);not null"`
	LowerBound      float64 `json:"lower_bound" gorm:"type:decimal(14,4)"` // Confidence interval
	UpperBound      float64 `json:"upper_bound" gorm:"type:decimal(14,4)"`
	ConfidenceLevel float64 `json:"confidence_level" gorm:"type:decimal(5,2);default:0.95"`

	// Actual value (filled after the fact for model monitoring)
	ActualValue      *float64   `json:"actual_value,omitempty" gorm:"type:decimal(14,4)"`
	ActualRecordedAt *time.Time `json:"actual_recorded_at,omitempty"`

	// Features used for prediction
	Features datatypes.JSONType[map[string]any] `json:"features,omitempty" gorm:"type:jsonb"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	ForecastModel *interface{} `json:"-" gorm:"foreignKey:ModelID;references:ID"`
}

// TableName returns the table name.
func (ForecastPrediction) TableName() string {
	return "forecast_predictions"
}

// Error calculates the prediction error if actual value is available.
func (p *ForecastPrediction) Error() *float64 {
	if p.ActualValue == nil {
		return nil
	}
	err := *p.ActualValue - p.PredictedValue
	return &err
}

// AbsoluteError returns absolute error.
func (p *ForecastPrediction) AbsoluteError() *float64 {
	if p.ActualValue == nil {
		return nil
	}
	err := *p.ActualValue - p.PredictedValue
	if err < 0 {
		err = -err
	}
	return &err
}

// PercentageError returns percentage error.
func (p *ForecastPrediction) PercentageError() *float64 {
	if p.ActualValue == nil || *p.ActualValue == 0 {
		return nil
	}
	err := (*p.ActualValue - p.PredictedValue) / *p.ActualValue * 100
	return &err
}
