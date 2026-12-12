package experiments

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ExperimentStatus represents the status of an A/B experiment.
type ExperimentStatus string

const (
	ExperimentStatusDraft     ExperimentStatus = "DRAFT"
	ExperimentStatusRunning   ExperimentStatus = "RUNNING"
	ExperimentStatusPaused    ExperimentStatus = "PAUSED"
	ExperimentStatusCompleted ExperimentStatus = "COMPLETED"
	ExperimentStatusArchived  ExperimentStatus = "ARCHIVED"
)

// ExperimentType represents the type of experiment.
type ExperimentType string

const (
	ExperimentTypeFeature        ExperimentType = "FEATURE"        // Feature flag
	ExperimentTypeUI             ExperimentType = "UI"             // UI/UX change
	ExperimentTypePricing        ExperimentType = "PRICING"        // Price test
	ExperimentTypePromo          ExperimentType = "PROMO"          // Promo code test
	ExperimentTypeRecommendation ExperimentType = "RECOMMENDATION" // Recommendation algorithm
	ExperimentTypeNotification   ExperimentType = "NOTIFICATION"   // Notification timing/content
	ExperimentTypeCheckout       ExperimentType = "CHECKOUT"       // Checkout flow
)

// Variant represents a variant in an experiment.
type Variant struct {
	gorm.Model

	ExperimentID uint `json:"experiment_id" form:"experiment_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:120;not null"` // control, treatment_a, treatment_b
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	// Traffic allocation (percentage, sum should be 100)
	TrafficPercent int `json:"traffic_percent" form:"traffic_percent" gorm:"default:0"` // 0-100

	// Configuration (JSON)
	Config datatypes.JSONType[map[string]any] `json:"config,omitempty" gorm:"type:jsonb"`

	// Metrics
	IsControl bool `json:"is_control" form:"is_control" gorm:"default:false"` // Control variant

	// Stats (updated periodically)
	ParticipantsCount int64   `json:"participants_count" gorm:"default:0"`
	ConversionsCount  int64   `json:"conversions_count" gorm:"default:0"`
	ConversionRate    float64 `json:"conversion_rate" gorm:"type:decimal(6,4);default:0"` // 0-100
	RevenuePerUser    float64 `json:"revenue_per_user" gorm:"type:decimal(14,2);default:0"`

	// Statistical significance
	PValue      float64 `json:"p_value" gorm:"type:decimal(8,6);default:1"`
	Confidence  float64 `json:"confidence" gorm:"type:decimal(5,2);default:0"`   // 0-100
	LiftPercent float64 `json:"lift_percent" gorm:"type:decimal(8,4);default:0"` // % lift vs control
}

// Experiment represents an A/B test experiment.
type Experiment struct {
	gorm.Model

	Name        string `json:"name" form:"name" gorm:"size:120;uniqueIndex;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`
	Hypothesis  string `json:"hypothesis,omitempty" form:"hypothesis" gorm:"size:1000"`

	Type   ExperimentType   `json:"type" form:"type" gorm:"size:64;index"`
	Status ExperimentStatus `json:"status" form:"status" gorm:"size:32;default:'DRAFT';index"`

	// Targeting
	TargetAudience string                             `json:"target_audience,omitempty" form:"target_audience" gorm:"size:64"` // ALL, NEW_USERS, LOYALTY_GOLD, etc.
	TargetingRules datatypes.JSONType[map[string]any] `json:"targeting_rules,omitempty" gorm:"type:jsonb"`                     // Complex rules

	// Traffic allocation
	TotalTrafficPercent int `json:"total_traffic_percent" form:"total_traffic_percent" gorm:"default:100"` // 0-100

	// Schedule
	StartAt *time.Time `json:"start_at,omitempty" form:"start_at" gorm:"index"`
	EndAt   *time.Time `json:"end_at,omitempty" form:"end_at" gorm:"index"`

	// Minimum sample size per variant
	MinSampleSize int `json:"min_sample_size" form:"min_sample_size" gorm:"default:1000"`

	// Primary metric
	PrimaryMetric   string `json:"primary_metric" form:"primary_metric" gorm:"size:64"`                        // CONVERSION_RATE, REVENUE_PER_USER, RETENTION_D7, etc.
	MetricDirection string `json:"metric_direction" form:"metric_direction" gorm:"size:32;default:'INCREASE'"` // INCREASE, DECREASE

	// Statistical settings
	SignificanceLevel       float64 `json:"significance_level" form:"significance_level" gorm:"type:decimal(4,3);default:0.05"`               // 0.05 = 95%
	MinimumDetectableEffect float64 `json:"minimum_detectable_effect" form:"minimum_detectable_effect" gorm:"type:decimal(6,4);default:0.01"` // 1%

	// Variants
	Variants []Variant `json:"-" gorm:"foreignKey:ExperimentID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Results (computed)
	WinnerVariantID *uint  `json:"winner_variant_id,omitempty" gorm:"index"`
	Conclusion      string `json:"conclusion,omitempty" form:"conclusion" gorm:"type:text"`

	// Metadata
	OwnerID  *uint                              `json:"owner_id,omitempty" form:"owner_id" gorm:"index"`
	Tags     datatypes.JSONType[[]string]       `json:"tags,omitempty" gorm:"type:jsonb"`
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (e *Experiment) BeforeCreate(tx *gorm.DB) error {
	if e.SignificanceLevel == 0 {
		e.SignificanceLevel = 0.05
	}
	if e.MinimumDetectableEffect == 0 {
		e.MinimumDetectableEffect = 0.01
	}
	if e.MetricDirection == "" {
		e.MetricDirection = "INCREASE"
	}
	return nil
}

// IsActive checks if the experiment is currently running.
func (e *Experiment) IsActive(now time.Time) bool {
	if e.Status != ExperimentStatusRunning {
		return false
	}
	if e.StartAt != nil && now.Before(*e.StartAt) {
		return false
	}
	if e.EndAt != nil && now.After(*e.EndAt) {
		return false
	}
	return true
}

// GetControlVariant returns the control variant.
func (e *Experiment) GetControlVariant() *Variant {
	for i := range e.Variants {
		if e.Variants[i].IsControl {
			return &e.Variants[i]
		}
	}
	return nil
}

// GetTreatmentVariants returns all treatment variants.
func (e *Experiment) GetTreatmentVariants() []Variant {
	var treatments []Variant
	for i := range e.Variants {
		if !e.Variants[i].IsControl {
			treatments = append(treatments, e.Variants[i])
		}
	}
	return treatments
}

// ExperimentAssignment represents a user's assignment to an experiment variant.
type ExperimentAssignment struct {
	gorm.Model

	ExperimentID uint `json:"experiment_id" form:"experiment_id" gorm:"index;not null"`
	VariantID    uint `json:"variant_id" form:"variant_id" gorm:"index;not null"`

	CustomerID uint `json:"customer_id" form:"customer_id" gorm:"uniqueIndex:idx_exp_customer;not null"`

	// Assignment method
	AssignedBy string `json:"assigned_by" form:"assigned_by" gorm:"size:32;default:'RANDOM'"` // RANDOM, RULE, MANUAL

	// Tracking
	FirstSeenAt  time.Time `json:"first_seen_at" gorm:"index"`
	LastActiveAt time.Time `json:"last_active_at" gorm:"index"`

	// Events
	ExposedCount int        `json:"exposed_count" gorm:"default:0"`
	Converted    bool       `json:"converted" gorm:"default:false;index"`
	ConvertedAt  *time.Time `json:"converted_at,omitempty" gorm:"index"`
	Revenue      float64    `json:"revenue" gorm:"type:decimal(14,2);default:0"`

	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// AssignVariant assigns a customer to a variant using consistent hashing.
func AssignVariant(db *gorm.DB, experiment *Experiment, customerID uint) (*ExperimentAssignment, error) {
	// Check existing assignment
	var existing ExperimentAssignment
	err := db.Where("experiment_id = ? AND customer_id = ?", experiment.ID, customerID).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	// Check if customer matches targeting
	if !matchesTargeting(experiment, customerID) {
		return nil, gorm.ErrRecordNotFound // Not eligible
	}

	// Check traffic allocation
	if !inTrafficAllocation(experiment, customerID) {
		return nil, gorm.ErrRecordNotFound // Not in traffic
	}

	// Consistent hash assignment
	variant := selectVariantByHash(experiment, customerID)

	assignment := ExperimentAssignment{
		ExperimentID: experiment.ID,
		VariantID:    variant.ID,
		CustomerID:   customerID,
		AssignedBy:   "RANDOM",
		FirstSeenAt:  time.Now().UTC(),
		LastActiveAt: time.Now().UTC(),
	}

	if err := db.Create(&assignment).Error; err != nil {
		return nil, err
	}

	// Increment participant count
	db.Model(&Variant{}).Where("id = ?", variant.ID).Update("participants_count", gorm.Expr("participants_count + 1"))

	return &assignment, nil
}

// matchesTargeting checks if customer matches experiment targeting rules.
func matchesTargeting(experiment *Experiment, customerID uint) bool {
	if experiment.TargetAudience == "" || experiment.TargetAudience == "ALL" {
		return true
	}
	// TODO: Implement targeting rules evaluation
	// Would check: loyalty tier, new user, location, etc.
	return true
}

// inTrafficAllocation checks if customer is in the traffic allocation.
func inTrafficAllocation(experiment *Experiment, customerID uint) bool {
	if experiment.TotalTrafficPercent >= 100 {
		return true
	}
	// Consistent hash based on customer ID and experiment ID
	hash := consistentHash(customerID, experiment.ID)
	return hash < experiment.TotalTrafficPercent
}

// selectVariantByHash selects a variant using consistent hashing.
func selectVariantByHash(experiment *Experiment, customerID uint) Variant {
	hash := consistentHash(customerID, experiment.ID*1000) // Different salt
	cumulative := 0
	for _, v := range experiment.Variants {
		cumulative += v.TrafficPercent
		if hash < cumulative {
			return v
		}
	}
	// Fallback to control
	for _, v := range experiment.Variants {
		if v.IsControl {
			return v
		}
	}
	return experiment.Variants[0]
}

// consistentHash generates a consistent hash (0-99) for customer+experiment.
func consistentHash(customerID, experimentID uint) int {
	// Simple deterministic hash
	combined := (customerID * 31) ^ (experimentID * 17)
	return int(combined % 100)
}

// RecordExposure records that a customer was exposed to an experiment variant.
func RecordExposure(db *gorm.DB, experimentID, customerID uint) error {
	return db.Model(&ExperimentAssignment{}).
		Where("experiment_id = ? AND customer_id = ?", experimentID, customerID).
		Updates(map[string]any{
			"exposed_count":  gorm.Expr("exposed_count + 1"),
			"last_active_at": time.Now().UTC(),
		}).Error
}

// RecordConversion records a conversion for an experiment assignment.
func RecordConversion(db *gorm.DB, experimentID, customerID uint, revenue float64) error {
	now := time.Now().UTC()
	return db.Model(&ExperimentAssignment{}).
		Where("experiment_id = ? AND customer_id = ?", experimentID, customerID).
		Updates(map[string]any{
			"converted":      true,
			"converted_at":   now,
			"revenue":        gorm.Expr("revenue + ?", revenue),
			"last_active_at": now,
		}).Error
}

// GetAssignment gets a customer's experiment assignment.
func GetAssignment(db *gorm.DB, experimentID, customerID uint) (*ExperimentAssignment, error) {
	var assignment ExperimentAssignment
	err := db.Where("experiment_id = ? AND customer_id = ?", experimentID, customerID).First(&assignment).Error
	return &assignment, err
}

// GetAssignments gets all assignments for an experiment.
func GetAssignments(db *gorm.DB, experimentID uint, page, limit int) ([]ExperimentAssignment, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	offset := (page - 1) * limit

	var total int64
	db.Model(&ExperimentAssignment{}).Where("experiment_id = ?", experimentID).Count(&total)

	var assignments []ExperimentAssignment
	db.Where("experiment_id = ?", experimentID).
		Order("first_seen_at DESC").
		Limit(limit).Offset(offset).
		Find(&assignments)

	return assignments, total, nil
}

// ==================== EXPERIMENT SERVICE ====================

// ExperimentService manages A/B experiments.
type ExperimentService struct {
	db *gorm.DB
}

// NewExperimentService creates a new experiment service.
func NewExperimentService(db *gorm.DB) *ExperimentService {
	return &ExperimentService{db: db}
}

// CreateExperiment creates a new experiment.
func (s *ExperimentService) CreateExperiment(exp *Experiment) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(exp).Error; err != nil {
			return err
		}
		for i := range exp.Variants {
			exp.Variants[i].ExperimentID = exp.ID
			if err := tx.Create(&exp.Variants[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// StartExperiment starts an experiment.
func (s *ExperimentService) StartExperiment(experimentID uint) error {
	now := time.Now().UTC()
	return s.db.Model(&Experiment{}).
		Where("id = ? AND status = ?", experimentID, ExperimentStatusDraft).
		Updates(map[string]any{
			"status":   ExperimentStatusRunning,
			"start_at": now,
		}).Error
}

// PauseExperiment pauses an experiment.
func (s *ExperimentService) PauseExperiment(experimentID uint) error {
	return s.db.Model(&Experiment{}).
		Where("id = ? AND status = ?", experimentID, ExperimentStatusRunning).
		Update("status", ExperimentStatusPaused).Error
}

// ResumeExperiment resumes a paused experiment.
func (s *ExperimentService) ResumeExperiment(experimentID uint) error {
	return s.db.Model(&Experiment{}).
		Where("id = ? AND status = ?", experimentID, ExperimentStatusPaused).
		Update("status", ExperimentStatusRunning).Error
}

// CompleteExperiment completes an experiment and determines winner.
func (s *ExperimentService) CompleteExperiment(experimentID uint) error {
	// Calculate stats for each variant
	var variants []Variant
	s.db.Where("experiment_id = ?", experimentID).Find(&variants)

	// Find winner based on primary metric
	var winner *Variant
	for i := range variants {
		v := &variants[i]
		v.ConversionRate = float64(v.ConversionsCount) / float64(v.ParticipantsCount) * 100
		s.db.Save(v)

		if winner == nil || s.isBetter(v, winner) {
			winner = v
		}
	}

	updates := map[string]any{
		"status":     ExperimentStatusCompleted,
		"conclusion": s.generateConclusion(variants, winner),
	}
	if winner != nil {
		updates["winner_variant_id"] = winner.ID
	}

	return s.db.Model(&Experiment{}).Where("id = ?", experimentID).Updates(updates).Error
}

// isBetter compares two variants based on primary metric.
func (s *ExperimentService) isBetter(a, b *Variant) bool {
	// Simplified: compare conversion rate
	// Real implementation would use statistical significance testing
	return a.ConversionRate > b.ConversionRate
}

// generateConclusion generates a human-readable conclusion.
func (s *ExperimentService) generateConclusion(variants []Variant, winner *Variant) string {
	if winner == nil {
		return "No clear winner detected. All variants performed similarly."
	}

	control := ""
	for _, v := range variants {
		if v.IsControl {
			control = v.Name
			break
		}
	}

	if winner.IsControl {
		return "Control variant performed best. No change recommended."
	}

	lift := 0.0
	for _, v := range variants {
		if v.IsControl && v.ConversionRate > 0 {
			lift = (winner.ConversionRate - v.ConversionRate) / v.ConversionRate * 100
			break
		}
	}

	return winner.Name + " outperformed " + control + " with " + formatFloat(lift, 1) + "% lift in conversion rate."
}

func formatFloat(f float64, precision int) string {
	// Simple formatting
	return ""
}

// GetExperiment returns an experiment with variants.
func (s *ExperimentService) GetExperiment(experimentID uint) (*Experiment, error) {
	var exp Experiment
	err := s.db.Preload("Variants").First(&exp, experimentID).Error
	return &exp, err
}

// ListExperiments lists experiments with pagination.
func (s *ExperimentService) ListExperiments(page, limit int, status *ExperimentStatus) ([]Experiment, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := s.db.Model(&Experiment{}).Order("created_at DESC")
	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Count(&total)

	var experiments []Experiment
	q.Preload("Variants").Limit(limit).Offset(offset).Find(&experiments)

	return experiments, total, nil
}

// GetVariantConfig returns the config for a customer's assigned variant.
func (s *ExperimentService) GetVariantConfig(experimentID, customerID uint) (map[string]any, error) {
	assignment, err := GetAssignment(s.db, experimentID, customerID)
	if err != nil {
		return nil, err
	}

	var variant Variant
	if err := s.db.First(&variant, assignment.VariantID).Error; err != nil {
		return nil, err
	}

	return variant.Config.Data(), nil
}

// IsInExperiment checks if customer is in an active experiment.
func (s *ExperimentService) IsInExperiment(experimentID, customerID uint) (bool, *Variant, error) {
	assignment, err := GetAssignment(s.db, experimentID, customerID)
	if err != nil {
		return false, nil, err
	}

	var exp Experiment
	if err := s.db.First(&exp, experimentID).Error; err != nil {
		return false, nil, err
	}

	if !exp.IsActive(time.Now().UTC()) {
		return false, nil, nil
	}

	var variant Variant
	s.db.First(&variant, assignment.VariantID)
	return true, &variant, nil
}
