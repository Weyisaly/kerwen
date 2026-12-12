package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/experiments"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== A/B TESTING EXPERIMENTS ====================

// GetExperimentVariant gets the variant config for the customer's assigned variant in an experiment.
func GetExperimentVariant(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	experimentIDStr := strings.TrimSpace(c.Param("id"))
	experimentID, err := strconv.ParseUint(experimentIDStr, 10, 64)
	if err != nil || experimentID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	inExperiment, variant, err := expService.IsInExperiment(uint(experimentID), customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	if !inExperiment {
		c.JSON(http.StatusOK, gin.H{
			"in_experiment": false,
			"config":        nil,
		})
		return
	}

	config, err := expService.GetVariantConfig(uint(experimentID), customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"in_experiment": true,
		"variant": gin.H{
			"id":         variant.ID,
			"name":       variant.Name,
			"is_control": variant.IsControl,
			"config":     config,
		},
	})
}

// GetActiveExperiments returns all active experiments for the customer.
func GetActiveExperiments(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	// Get all running experiments
	expService := experiments.NewExperimentService(database.DB)
	experimentsList, _, err := expService.ListExperiments(1, 100, ptrStatus(experiments.ExperimentStatusRunning))
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	now := time.Now()
	activeExperiments := make([]gin.H, 0)

	for _, exp := range experimentsList {
		if !exp.IsActive(now) {
			continue
		}

		// Check if customer is in this experiment
		inExp, variant, err := expService.IsInExperiment(exp.ID, customerID)
		if err != nil {
			continue
		}

		if inExp {
			activeExperiments = append(activeExperiments, gin.H{
				"experiment_id":   exp.ID,
				"experiment_name": exp.Name,
				"variant": gin.H{
					"id":         variant.ID,
					"name":       variant.Name,
					"is_control": variant.IsControl,
				},
				"config": func() map[string]any {
					cfg, _ := expService.GetVariantConfig(exp.ID, customerID)
					return cfg
				}(),
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": activeExperiments})
}

// RecordExperimentExposure records that the customer was exposed to an experiment variant.
func RecordExperimentExposure(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		ExperimentID uint `json:"experiment_id" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := experiments.RecordExposure(database.DB, req.ExperimentID, customerID); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "exposure recorded"})
}

// RecordExperimentConversion records a conversion for an experiment.
func RecordExperimentConversion(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		ExperimentID uint    `json:"experiment_id" binding:"required"`
		Revenue      float64 `json:"revenue"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := experiments.RecordConversion(database.DB, req.ExperimentID, customerID, req.Revenue); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "conversion recorded"})
}

// ==================== ADMIN EXPERIMENT MANAGEMENT ====================

// AdminCreateExperiment creates a new experiment (admin only).
func AdminCreateExperiment(c *gin.Context) {
	var req experiments.Experiment
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if len(req.Variants) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least 2 variants required"})
		return
	}

	// Validate variants
	controlCount := 0
	totalTraffic := 0
	for i := range req.Variants {
		if req.Variants[i].IsControl {
			controlCount++
		}
		totalTraffic += req.Variants[i].TrafficPercent
	}

	if controlCount != 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "exactly one control variant required"})
		return
	}
	if totalTraffic != 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "total traffic percent must equal 100"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	if err := expService.CreateExperiment(&req); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": experimentToResponse(req)})
}

// AdminListExperiments lists all experiments (admin only).
func AdminListExperiments(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var status *experiments.ExperimentStatus
	if statusStr != "" {
		s := experiments.ExperimentStatus(statusStr)
		status = &s
	}

	expService := experiments.NewExperimentService(database.DB)
	exps, total, err := expService.ListExperiments(page, limit, status)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(exps))
	for _, exp := range exps {
		items = append(items, experimentToResponse(exp))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// AdminGetExperiment returns an experiment with variants (admin only).
func AdminGetExperiment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	exp, err := expService.GetExperiment(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "experiment not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": experimentToResponse(*exp)})
}

// AdminStartExperiment starts an experiment (admin only).
func AdminStartExperiment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	if err := expService.StartExperiment(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "experiment started"})
}

// AdminPauseExperiment pauses an experiment (admin only).
func AdminPauseExperiment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	if err := expService.PauseExperiment(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "experiment paused"})
}

// AdminResumeExperiment resumes a paused experiment (admin only).
func AdminResumeExperiment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	if err := expService.ResumeExperiment(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "experiment resumed"})
}

// AdminCompleteExperiment completes an experiment and determines winner (admin only).
func AdminCompleteExperiment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	expService := experiments.NewExperimentService(database.DB)
	if err := expService.CompleteExperiment(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "experiment completed"})
}

// AdminGetExperimentAssignments returns assignments for an experiment (admin only).
func AdminGetExperimentAssignments(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid experiment id"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	assignments, total, err := experiments.GetAssignments(database.DB, uint(id), page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(assignments))
	for _, a := range assignments {
		items = append(items, assignmentToResponse(a))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// ==================== RESPONSE HELPERS ====================

func experimentToResponse(exp experiments.Experiment) gin.H {
	variants := make([]gin.H, 0, len(exp.Variants))
	for _, v := range exp.Variants {
		variants = append(variants, gin.H{
			"id":               v.ID,
			"name":             v.Name,
			"description":      v.Description,
			"traffic_percent":  v.TrafficPercent,
			"is_control":       v.IsControl,
			"config":           v.Config.Data(),
			"participants":     v.ParticipantsCount,
			"conversions":      v.ConversionsCount,
			"conversion_rate":  v.ConversionRate,
			"revenue_per_user": v.RevenuePerUser,
			"p_value":          v.PValue,
			"confidence":       v.Confidence,
			"lift_percent":     v.LiftPercent,
		})
	}

	return gin.H{
		"id":                        exp.ID,
		"name":                      exp.Name,
		"description":               exp.Description,
		"hypothesis":                exp.Hypothesis,
		"type":                      string(exp.Type),
		"status":                    string(exp.Status),
		"target_audience":           exp.TargetAudience,
		"targeting_rules":           exp.TargetingRules.Data(),
		"total_traffic_percent":     exp.TotalTrafficPercent,
		"start_at":                  exp.StartAt,
		"end_at":                    exp.EndAt,
		"min_sample_size":           exp.MinSampleSize,
		"primary_metric":            exp.PrimaryMetric,
		"metric_direction":          exp.MetricDirection,
		"significance_level":        exp.SignificanceLevel,
		"minimum_detectable_effect": exp.MinimumDetectableEffect,
		"variants":                  variants,
		"winner_variant_id":         exp.WinnerVariantID,
		"conclusion":                exp.Conclusion,
		"created_at":                exp.CreatedAt,
		"updated_at":                exp.UpdatedAt,
	}
}

func assignmentToResponse(a experiments.ExperimentAssignment) gin.H {
	return gin.H{
		"id":             a.ID,
		"experiment_id":  a.ExperimentID,
		"variant_id":     a.VariantID,
		"customer_id":    a.CustomerID,
		"assigned_by":    a.AssignedBy,
		"first_seen_at":  a.FirstSeenAt,
		"last_active_at": a.LastActiveAt,
		"exposed_count":  a.ExposedCount,
		"converted":      a.Converted,
		"converted_at":   a.ConvertedAt,
		"revenue":        a.Revenue,
		"created_at":     a.CreatedAt,
	}
}

func ptrStatus(status experiments.ExperimentStatus) *experiments.ExperimentStatus {
	return &status
}
