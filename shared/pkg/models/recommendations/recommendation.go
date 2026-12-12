package recommendations

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// RecommendationType represents the type of recommendation.
type RecommendationType string

const (
	RecommendationTypePersonalized RecommendationType = "PERSONALIZED"               // Based on user behavior
	RecommendationTypeSimilar      RecommendationType = "SIMILAR"                    // Similar to viewed/purchased
	RecommendationTypeFrequent     RecommendationType = "FREQUENTLY_BOUGHT_TOGETHER" // Bought together
	RecommendationTypeTrending     RecommendationType = "TRENDING"                   // Popular now
	RecommendationTypeReorder      RecommendationType = "REORDER"                    // Likely to reorder
	RecommendationTypeCategory     RecommendationType = "CATEGORY_AFFINITY"          // Category preference
	RecommendationTypePriceDrop    RecommendationType = "PRICE_DROP"                 // Price alert
	RecommendationTypeNewArrival   RecommendationType = "NEW_ARRIVAL"                // New products in favorite categories
	RecommendationTypeSeasonal     RecommendationType = "SEASONAL"                   // Seasonal recommendations
	RecommendationTypeCrossSell    RecommendationType = "CROSS_SELL"                 // Cross-sell at checkout
)

// RecommendationSource represents where the recommendation came from.
type RecommendationSource string

const (
	RecommendationSourceML               RecommendationSource = "ML_MODEL"          // ML model prediction
	RecommendationSourceCollaborative    RecommendationSource = "COLLABORATIVE"     // Collaborative filtering
	RecommendationSourceContent          RecommendationSource = "CONTENT_BASED"     // Content-based
	RecommendationSourceHybrid           RecommendationSource = "HYBRID"            // Hybrid approach
	RecommendationSourceRule             RecommendationSource = "RULE_BASED"        // Business rules
	RecommendationSourceBusinessLogistic RecommendationSource = "BUSINESS_LOGISTIC" // From business_logistic ML
)

// Recommendation represents a product recommendation for a customer.
type Recommendation struct {
	gorm.Model

	CustomerID uint `json:"customer_id" form:"customer_id" gorm:"index;not null"`

	ProductID uint  `json:"product_id" form:"product_id" gorm:"index;not null"`
	VariantID *uint `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`

	Type   RecommendationType   `json:"type" form:"type" gorm:"size:64;index"`
	Source RecommendationSource `json:"source" form:"source" gorm:"size:64;index"`
	Score  float64              `json:"score" form:"score" gorm:"type:decimal(6,4);not null"` // 0.0 - 1.0
	Rank   int                  `json:"rank" form:"rank" gorm:"index"`                        // Position in list

	// Explanation
	Reason     string `json:"reason,omitempty" form:"reason" gorm:"size:256"`          // Human-readable reason
	ReasonCode string `json:"reason_code,omitempty" form:"reason_code" gorm:"size:64"` // Machine-readable

	// Context
	Context      datatypes.JSONType[map[string]any] `json:"context,omitempty" gorm:"type:jsonb"`                       // Additional context
	ExperimentID *uint                              `json:"experiment_id,omitempty" form:"experiment_id" gorm:"index"` // A/B test

	// Tracking
	ImpressedAt   *time.Time `json:"impressed_at,omitempty" gorm:"index"`
	ClickedAt     *time.Time `json:"clicked_at,omitempty" gorm:"index"`
	AddedToCartAt *time.Time `json:"added_to_cart_at,omitempty"`
	PurchasedAt   *time.Time `json:"purchased_at,omitempty"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// RecommendationBatch represents a batch of recommendations generated for a customer.
type RecommendationBatch struct {
	gorm.Model

	CustomerID uint                 `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Type       RecommendationType   `json:"type" form:"type" gorm:"size:64;index"`
	Source     RecommendationSource `json:"source" form:"source" gorm:"size:64"`

	ModelVersion string    `json:"model_version,omitempty" form:"model_version" gorm:"size:64"`
	GeneratedAt  time.Time `json:"generated_at" gorm:"index"`

	Recommendations []Recommendation `json:"-" gorm:"foreignKey:CustomerID;references:CustomerID"`
	Count           int              `json:"count"`
}

// CreateRecommendations creates multiple recommendations in a batch.
func CreateRecommendations(db *gorm.DB, batch *RecommendationBatch) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(batch).Error; err != nil {
			return err
		}
		for i := range batch.Recommendations {
			batch.Recommendations[i].CustomerID = batch.CustomerID
			batch.Recommendations[i].Type = batch.Type
			batch.Recommendations[i].Source = batch.Source
			if err := tx.Create(&batch.Recommendations[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetRecommendations returns recommendations for a customer.
func GetRecommendations(db *gorm.DB, customerID uint, recType *RecommendationType, source *RecommendationSource, limit int, offset int) ([]Recommendation, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	q := db.Where("customer_id = ?", customerID).
		Where("(impressed_at IS NULL OR impressed_at > ?)", time.Now().UTC().Add(-30*24*time.Hour))

	if recType != nil {
		q = q.Where("type = ?", *recType)
	}
	if source != nil {
		q = q.Where("source = ?", *source)
	}

	var total int64
	q.Model(&Recommendation{}).Count(&total)

	var recommendations []Recommendation
	err := q.Order("score DESC, rank ASC").
		Limit(limit).Offset(offset).
		Find(&recommendations).Error

	return recommendations, total, err
}

// MarkImpressed marks recommendations as impressed (shown to user).
func MarkImpressed(db *gorm.DB, recommendationIDs []uint) error {
	now := time.Now().UTC()
	return db.Model(&Recommendation{}).
		Where("id IN ?", recommendationIDs).
		Update("impressed_at", now).Error
}

// MarkClicked marks a recommendation as clicked.
func MarkClicked(db *gorm.DB, recommendationID uint) error {
	now := time.Now().UTC()
	return db.Model(&Recommendation{}).
		Where("id = ?", recommendationID).
		Update("clicked_at", now).Error
}

// MarkAddedToCart marks a recommendation as added to cart.
func MarkAddedToCart(db *gorm.DB, recommendationID uint) error {
	now := time.Now().UTC()
	return db.Model(&Recommendation{}).
		Where("id = ?", recommendationID).
		Update("added_to_cart_at", now).Error
}

// MarkPurchased marks a recommendation as purchased.
func MarkPurchased(db *gorm.DB, recommendationID uint) error {
	now := time.Now().UTC()
	return db.Model(&Recommendation{}).
		Where("id = ?", recommendationID).
		Update("purchased_at", now).Error
}

// GetRecommendationStats returns stats for recommendations.
func GetRecommendationStats(db *gorm.DB, customerID uint, days int) (map[string]any, error) {
	since := time.Now().UTC().AddDate(0, 0, -days)

	var stats struct {
		TotalGenerated   int64
		TotalImpressed   int64
		TotalClicked     int64
		TotalAddedToCart int64
		TotalPurchased   int64
		CTR              float64
		ConversionRate   float64
	}

	db.Model(&Recommendation{}).
		Where("customer_id = ? AND created_at >= ?", customerID, since).
		Count(&stats.TotalGenerated)

	db.Model(&Recommendation{}).
		Where("customer_id = ? AND impressed_at IS NOT NULL AND impressed_at >= ?", customerID, since).
		Count(&stats.TotalImpressed)

	db.Model(&Recommendation{}).
		Where("customer_id = ? AND clicked_at IS NOT NULL AND clicked_at >= ?", customerID, since).
		Count(&stats.TotalClicked)

	db.Model(&Recommendation{}).
		Where("customer_id = ? AND added_to_cart_at IS NOT NULL AND added_to_cart_at >= ?", customerID, since).
		Count(&stats.TotalAddedToCart)

	db.Model(&Recommendation{}).
		Where("customer_id = ? AND purchased_at IS NOT NULL AND purchased_at >= ?", customerID, since).
		Count(&stats.TotalPurchased)

	if stats.TotalImpressed > 0 {
		stats.CTR = float64(stats.TotalClicked) / float64(stats.TotalImpressed) * 100
	}
	if stats.TotalClicked > 0 {
		stats.ConversionRate = float64(stats.TotalPurchased) / float64(stats.TotalClicked) * 100
	}

	return map[string]any{
		"total_generated":         stats.TotalGenerated,
		"total_impressed":         stats.TotalImpressed,
		"total_clicked":           stats.TotalClicked,
		"total_added_to_cart":     stats.TotalAddedToCart,
		"total_purchased":         stats.TotalPurchased,
		"ctr_percent":             stats.CTR,
		"conversion_rate_percent": stats.ConversionRate,
	}, nil
}

// ==================== RECOMMENDATION ENGINE INTERFACE ====================

// RecommendationEngine defines the interface for recommendation engines.
type RecommendationEngine interface {
	// GenerateRecommendations generates recommendations for a customer.
	GenerateRecommendations(ctx Context, customerID uint, req GenerateRequest) (*GenerateResponse, error)

	// GetModelInfo returns information about the model.
	GetModelInfo() ModelInfo
}

// Context is a generic context interface.
type Context interface{}

// GenerateRequest represents a request to generate recommendations.
type GenerateRequest struct {
	CustomerID        uint
	Types             []RecommendationType // Types to generate
	MaxPerType        int                  // Max recommendations per type
	ExcludeProductIDs []uint               // Products to exclude (already in cart, etc.)
	Context           map[string]any       // Additional context (location, time, etc.)
}

// GenerateResponse represents the response from recommendation generation.
type GenerateResponse struct {
	Recommendations []Recommendation
	ModelVersion    string
	GeneratedAt     time.Time
}

// ModelInfo represents information about a recommendation model.
type ModelInfo struct {
	Name        string
	Version     string
	Description string
	Types       []RecommendationType
	Features    []string
	Accuracy    map[string]float64
	UpdatedAt   time.Time
}

// ==================== BUSINESS LOGISTIC ML INTEGRATION ====================

// BusinessLogisticMLClient integrates with business_logistic ML forecasting service.
type BusinessLogisticMLClient struct {
	BaseURL    string
	APIKey     string
	HTTPClient interface{} // *http.Client
}

// DemandForecastRequest requests demand forecast from business_logistic.
type DemandForecastRequest struct {
	BusinessID  uint      `json:"business_id"`
	ProductIDs  []uint    `json:"product_ids"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	Granularity string    `json:"granularity"` // HOURLY, DAILY, WEEKLY
}

// DemandForecastResponse contains demand predictions.
type DemandForecastResponse struct {
	Predictions []DemandPrediction `json:"predictions"`
	ModelInfo   ModelInfo          `json:"model_info"`
}

// DemandPrediction represents a single demand prediction.
type DemandPrediction struct {
	ProductID       uint      `json:"product_id"`
	VariantID       *uint     `json:"variant_id,omitempty"`
	PredictedDemand float64   `json:"predicted_demand"`
	Confidence      float64   `json:"confidence"`
	Date            time.Time `json:"date"`
}

// ETAPredictionRequest requests ETA prediction from business_logistic.
type ETAPredictionRequest struct {
	OrderID     uint      `json:"order_id"`
	OriginLat   float64   `json:"origin_lat"`
	OriginLng   float64   `json:"origin_lng"`
	DestLat     float64   `json:"dest_lat"`
	DestLng     float64   `json:"dest_lng"`
	OrderTime   time.Time `json:"order_time"`
	VehicleType string    `json:"vehicle_type"`
	Traffic     string    `json:"traffic"` // LOW, MEDIUM, HIGH
}

// ETAPredictionResponse contains ETA prediction.
type ETAPredictionResponse struct {
	ETAMinutes    int     `json:"eta_minutes"`
	Confidence    float64 `json:"confidence"`
	RouteDistance float64 `json:"route_distance_km"`
	TrafficFactor float64 `json:"traffic_factor"`
}

// DriverAllocationRequest requests optimal driver allocation.
type DriverAllocationRequest struct {
	ZoneID       uint    `json:"zone_id"`
	TimeWindow   string  `json:"time_window"` // e.g., "18:00-20:00"
	OrderCount   int     `json:"order_count"`
	AvgOrderSize float64 `json:"avg_order_size"`
}

// DriverAllocationResponse contains driver allocation recommendation.
type DriverAllocationResponse struct {
	RecommendedDrivers   int     `json:"recommended_drivers"`
	Confidence           float64 `json:"confidence"`
	EstimatedUtilization float64 `json:"estimated_utilization"`
}

// BusinessLogisticMLInterface defines the interface for business_logistic ML integration.
type BusinessLogisticMLInterface interface {
	// GetDemandForecast gets demand forecast for products.
	GetDemandForecast(ctx Context, req DemandForecastRequest) (*DemandForecastResponse, error)

	// GetETAPrediction gets ETA prediction for delivery.
	GetETAPrediction(ctx Context, req ETAPredictionRequest) (*ETAPredictionResponse, error)

	// GetDriverAllocation gets driver allocation recommendation.
	GetDriverAllocation(ctx Context, req DriverAllocationRequest) (*DriverAllocationResponse, error)

	// GetPersonalizedRecommendations gets ML-based personalized recommendations.
	GetPersonalizedRecommendations(ctx Context, customerID uint, req GenerateRequest) (*GenerateResponse, error)
}

// MockBusinessLogisticMLClient is a mock implementation for testing.
type MockBusinessLogisticMLClient struct{}

func (m *MockBusinessLogisticMLClient) GetDemandForecast(ctx Context, req DemandForecastRequest) (*DemandForecastResponse, error) {
	return &DemandForecastResponse{
		Predictions: []DemandPrediction{},
		ModelInfo: ModelInfo{
			Name:     "demand_forecast_v1",
			Version:  "1.0.0",
			Accuracy: map[string]float64{"mape": 0.15},
		},
	}, nil
}

func (m *MockBusinessLogisticMLClient) GetETAPrediction(ctx Context, req ETAPredictionRequest) (*ETAPredictionResponse, error) {
	return &ETAPredictionResponse{
		ETAMinutes:    25,
		Confidence:    0.85,
		RouteDistance: 5.2,
		TrafficFactor: 1.2,
	}, nil
}

func (m *MockBusinessLogisticMLClient) GetDriverAllocation(ctx Context, req DriverAllocationRequest) (*DriverAllocationResponse, error) {
	return &DriverAllocationResponse{
		RecommendedDrivers:   3,
		Confidence:           0.8,
		EstimatedUtilization: 0.75,
	}, nil
}

func (m *MockBusinessLogisticMLClient) GetPersonalizedRecommendations(ctx Context, customerID uint, req GenerateRequest) (*GenerateResponse, error) {
	// Generate mock recommendations
	recs := make([]Recommendation, 0, req.MaxPerType*len(req.Types))
	now := time.Now().UTC()

	for _, recType := range req.Types {
		for i := 0; i < req.MaxPerType; i++ {
			recs = append(recs, Recommendation{
				CustomerID: customerID,
				ProductID:  uint(100 + i),
				Type:       recType,
				Source:     RecommendationSourceBusinessLogistic,
				Score:      0.9 - float64(i)*0.1,
				Rank:       i + 1,
				Reason:     "Recommended based on your preferences",
				ReasonCode: "ML_PERSONALIZED",
			})
		}
	}

	return &GenerateResponse{
		Recommendations: recs,
		ModelVersion:    "rec_hybrid_v2",
		GeneratedAt:     now,
	}, nil
}

// ==================== RECOMMENDATION SERVICE ====================

// RecommendationService orchestrates recommendation generation.
type RecommendationService struct {
	db                *gorm.DB
	mlClient          BusinessLogisticMLInterface
	cache             CacheInterface
	defaultMaxPerType int
}

// CacheInterface defines a simple cache interface.
type CacheInterface interface {
	Get(key string, dest interface{}) error
	Set(key string, value interface{}, ttl time.Duration) error
	Delete(key string) error
}

// NewRecommendationService creates a new recommendation service.
func NewRecommendationService(db *gorm.DB, mlClient BusinessLogisticMLInterface, cache CacheInterface) *RecommendationService {
	return &RecommendationService{
		db:                db,
		mlClient:          mlClient,
		cache:             cache,
		defaultMaxPerType: 10,
	}
}

// GenerateAndStore generates and stores recommendations for a customer.
func (s *RecommendationService) GenerateAndStore(ctx Context, customerID uint, req GenerateRequest) (*GenerateResponse, error) {
	if req.MaxPerType <= 0 {
		req.MaxPerType = s.defaultMaxPerType
	}

	// Try ML-based recommendations first
	if s.mlClient != nil {
		mlResp, err := s.mlClient.GetPersonalizedRecommendations(ctx, customerID, req)
		if err == nil && len(mlResp.Recommendations) > 0 {
			// Store in database
			batch := &RecommendationBatch{
				CustomerID:      customerID,
				Type:            req.Types[0],
				Source:          RecommendationSourceBusinessLogistic,
				ModelVersion:    mlResp.ModelVersion,
				GeneratedAt:     mlResp.GeneratedAt,
				Recommendations: mlResp.Recommendations,
				Count:           len(mlResp.Recommendations),
			}
			s.CreateRecommendations(batch)
			return mlResp, nil
		}
	}

	// Fallback to rule-based recommendations
	return s.generateRuleBased(customerID, req)
}

// generateRuleBased generates recommendations using business rules.
func (s *RecommendationService) generateRuleBased(customerID uint, req GenerateRequest) (*GenerateResponse, error) {
	// This would implement collaborative filtering, content-based, etc.
	// For now, return empty
	return &GenerateResponse{
		Recommendations: []Recommendation{},
		ModelVersion:    "rule_based_v1",
		GeneratedAt:     time.Now().UTC(),
	}, nil
}

// CreateRecommendations stores recommendations in database.
func (s *RecommendationService) CreateRecommendations(batch *RecommendationBatch) error {
	return CreateRecommendations(s.db, batch)
}

// GetRecommendations retrieves recommendations for a customer.
func (s *RecommendationService) GetRecommendations(customerID uint, recType *RecommendationType, source *RecommendationSource, limit, offset int) ([]Recommendation, int64, error) {
	return GetRecommendations(s.db, customerID, recType, source, limit, offset)
}

// TrackImpression tracks recommendation impressions.
func (s *RecommendationService) TrackImpression(recommendationIDs []uint) error {
	return MarkImpressed(s.db, recommendationIDs)
}

// TrackClick tracks recommendation clicks.
func (s *RecommendationService) TrackClick(recommendationID uint) error {
	return MarkClicked(s.db, recommendationID)
}

// TrackAddToCart tracks recommendation add to cart.
func (s *RecommendationService) TrackAddToCart(recommendationID uint) error {
	return MarkAddedToCart(s.db, recommendationID)
}

// TrackPurchase tracks recommendation purchases.
func (s *RecommendationService) TrackPurchase(recommendationID uint) error {
	return MarkPurchased(s.db, recommendationID)
}

// GetStats returns recommendation statistics.
func (s *RecommendationService) GetStats(customerID uint, days int) (map[string]any, error) {
	return GetRecommendationStats(s.db, customerID, days)
}
