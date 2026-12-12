package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"gorm.io/datatypes"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Dynamic Pricing Rules
// ---------------------------------------------------------------

// LogisticPricingRuleList returns pricing rules for the business.
func LogisticPricingRuleList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.LogisticsPricingRule{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.PricingRuleStatus(status))
	}
	if rType := strings.TrimSpace(c.Query("type")); rType != "" {
		q = q.Where("type = ?", logistics.PricingRuleType(rType))
	}
	if active := strings.TrimSpace(c.Query("active")); active != "" {
		isActive := active == "true" || active == "1"
		if isActive {
			now := time.Now()
			q = q.Where("status = ? AND (valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)",
				logistics.PricingRuleStatusActive, now, now)
		} else {
			q = q.Where("status != ?", logistics.PricingRuleStatusActive)
		}
	}

	q = q.Order("priority DESC, created_at DESC")

	utils.RespondPaginated[logistics.LogisticsPricingRule](c, q, "name", "type", "status", "multiplier", "created_at")
}

// LogisticPricingRuleCreate creates a new pricing rule.
func LogisticPricingRuleCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Name           string                 `json:"name" form:"name" binding:"required"`
		Description    string                 `json:"description,omitempty" form:"description"`
		Type           string                 `json:"type" form:"type" binding:"required"` // SURGE, HOLIDAY, VOLUME_DISCOUNT, etc.
		Status         string                 `json:"status,omitempty" form:"status"`      // DRAFT, ACTIVE, INACTIVE
		Priority       int                    `json:"priority" form:"priority"`
		Multiplier     float64                `json:"multiplier" form:"multiplier"`
		FixedAmount    float64                `json:"fixed_amount" form:"fixed_amount"`
		ValidFrom      string                 `json:"valid_from,omitempty" form:"valid_from"` // YYYY-MM-DD
		ValidTo        string                 `json:"valid_to,omitempty" form:"valid_to"`     // YYYY-MM-DD
		RecurrenceRule string                 `json:"recurrence_rule,omitempty" form:"recurrence_rule"`
		Conditions     map[string]interface{} `json:"conditions,omitempty" form:"conditions"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ruleType := logistics.PricingRuleType(req.Type)
	validTypes := map[logistics.PricingRuleType]bool{
		logistics.PricingRuleTypeSurge:        true,
		logistics.PricingRuleTypeHoliday:      true,
		logistics.PricingRuleTypeVolume:       true,
		logistics.PricingRuleTypeLoyalty:      true,
		logistics.PricingRuleTypeTimeWindow:   true,
		logistics.PricingRuleTypeZonePair:     true,
		logistics.PricingRuleTypeVehicleType:  true,
		logistics.PricingRuleTypeCustomerTier: true,
	}
	if !validTypes[ruleType] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rule type"})
		return
	}

	if req.Multiplier <= 0 {
		req.Multiplier = 1.0
	}

	status := logistics.PricingRuleStatusDraft
	if req.Status != "" {
		status = logistics.PricingRuleStatus(req.Status)
	}

	rule := logistics.LogisticsPricingRule{
		BusinessID:  businessID,
		Name:        req.Name,
		Description: req.Description,
		Type:        ruleType,
		Status:      status,
		Priority:    req.Priority,
		Multiplier:  req.Multiplier,
		FixedAmount: req.FixedAmount,
	}

	if req.ValidFrom != "" {
		if t, err := time.Parse("2006-01-02", req.ValidFrom); err == nil {
			rule.ValidFrom = &t
		}
	}
	if req.ValidTo != "" {
		if t, err := time.Parse("2006-01-02", req.ValidTo); err == nil {
			rule.ValidTo = &t
		}
	}

	rule.RecurrenceRule = req.RecurrenceRule
	if req.Conditions != nil {
		cond := logistics.PricingRuleConditions{}
		// Convert map to struct - this is a simplified conversion
		if v, ok := req.Conditions["origin_zone_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.OriginZoneIDs = append(cond.OriginZoneIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["dest_zone_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.DestZoneIDs = append(cond.DestZoneIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["exclude_zone_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.ExcludeZoneIDs = append(cond.ExcludeZoneIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["days_of_week"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.DaysOfWeek = append(cond.DaysOfWeek, int(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["start_hour"].(float64); ok {
			h := int(v)
			cond.StartHour = &h
		}
		if v, ok := req.Conditions["end_hour"].(float64); ok {
			h := int(v)
			cond.EndHour = &h
		}
		if v, ok := req.Conditions["timezone"].(string); ok {
			cond.Timezone = v
		}
		if v, ok := req.Conditions["min_weight_kg"].(float64); ok {
			cond.MinWeightKg = &v
		}
		if v, ok := req.Conditions["max_weight_kg"].(float64); ok {
			cond.MaxWeightKg = &v
		}
		if v, ok := req.Conditions["min_distance_km"].(float64); ok {
			cond.MinDistanceKm = &v
		}
		if v, ok := req.Conditions["max_distance_km"].(float64); ok {
			cond.MaxDistanceKm = &v
		}
		if v, ok := req.Conditions["min_order_value"].(float64); ok {
			cond.MinOrderValue = &v
		}
		if v, ok := req.Conditions["max_order_value"].(float64); ok {
			cond.MaxOrderValue = &v
		}
		if v, ok := req.Conditions["vehicle_type_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.VehicleTypeIDs = append(cond.VehicleTypeIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["required_vehicle_features"].([]interface{}); ok {
			for _, f := range v {
				if fStr, ok := f.(string); ok {
					cond.RequiredVehicleFeatures = append(cond.RequiredVehicleFeatures, fStr)
				}
			}
		}
		if v, ok := req.Conditions["customer_tier_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.CustomerTierIDs = append(cond.CustomerTierIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["customer_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.CustomerIDs = append(cond.CustomerIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["new_customers_only"].(bool); ok {
			cond.NewCustomersOnly = v
		}
		if v, ok := req.Conditions["tier_ids"].([]interface{}); ok {
			for _, id := range v {
				if idFloat, ok := id.(float64); ok {
					cond.TierIDs = append(cond.TierIDs, uint(idFloat))
				}
			}
		}
		if v, ok := req.Conditions["custom"].(map[string]interface{}); ok {
			cond.Custom = v
		}
		rule.Conditions = datatypes.NewJSONType(cond)
	}

	if err := database.DB.Create(&rule).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "pricing rule created", "data": rule})
}

// LogisticPricingRuleGet returns a single pricing rule.
func LogisticPricingRuleGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rule, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rule})
}

// LogisticPricingRuleUpdate updates a pricing rule.
func LogisticPricingRuleUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rule, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}

	var req struct {
		Name           *string                 `json:"name,omitempty" form:"name"`
		Description    *string                 `json:"description,omitempty" form:"description"`
		Type           *string                 `json:"type,omitempty" form:"type"`
		Status         *string                 `json:"status,omitempty" form:"status"`
		Priority       *int                    `json:"priority,omitempty" form:"priority"`
		Multiplier     *float64                `json:"multiplier,omitempty" form:"multiplier"`
		FixedAmount    *float64                `json:"fixed_amount,omitempty" form:"fixed_amount"`
		ValidFrom      *string                 `json:"valid_from,omitempty" form:"valid_from"`
		ValidTo        *string                 `json:"valid_to,omitempty" form:"valid_to"`
		RecurrenceRule *string                 `json:"recurrence_rule,omitempty" form:"recurrence_rule"`
		Conditions     *map[string]interface{} `json:"conditions,omitempty" form:"conditions"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Type != nil {
		ruleType := logistics.PricingRuleType(*req.Type)
		updates["type"] = ruleType
	}
	if req.Status != nil {
		updates["status"] = logistics.PricingRuleStatus(*req.Status)
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.Multiplier != nil {
		if *req.Multiplier <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "multiplier must be positive"})
			return
		}
		updates["multiplier"] = *req.Multiplier
	}
	if req.FixedAmount != nil {
		updates["fixed_amount"] = *req.FixedAmount
	}
	if req.ValidFrom != nil {
		if t, err := time.Parse("2006-01-02", *req.ValidFrom); err == nil {
			updates["valid_from"] = t
		}
	}
	if req.ValidTo != nil {
		if t, err := time.Parse("2006-01-02", *req.ValidTo); err == nil {
			updates["valid_to"] = t
		}
	}
	if req.RecurrenceRule != nil {
		updates["recurrence_rule"] = *req.RecurrenceRule
	}
	if req.Conditions != nil {
		updates["conditions"] = *req.Conditions
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&rule).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&rule, rule.ID)
	c.JSON(http.StatusOK, gin.H{"message": "pricing rule updated", "data": rule})
}

// LogisticPricingRuleDelete removes a pricing rule.
func LogisticPricingRuleDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rule, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}

	if err := database.DB.Delete(&rule).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "pricing rule deleted"})
}

// LogisticPricingRuleActivate activates a pricing rule.
func LogisticPricingRuleActivate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rule, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}

	if rule.Status == logistics.PricingRuleStatusActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule already active"})
		return
	}

	now := time.Now()
	if rule.ValidFrom != nil && now.Before(*rule.ValidFrom) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule not yet valid"})
		return
	}
	if rule.ValidTo != nil && now.After(*rule.ValidTo) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule expired"})
		return
	}

	rule.Status = logistics.PricingRuleStatusActive
	if err := database.DB.Save(&rule).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "pricing rule activated", "data": rule})
}

// LogisticPricingRuleDeactivate deactivates a pricing rule.
func LogisticPricingRuleDeactivate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rule, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}

	if rule.Status != logistics.PricingRuleStatusActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule not active"})
		return
	}

	rule.Status = logistics.PricingRuleStatusInactive
	if err := database.DB.Save(&rule).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "pricing rule deactivated", "data": rule})
}

// LogisticPricingRuleTest tests a pricing rule against a hypothetical delivery.
func LogisticPricingRuleTest(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		RuleID     uint    `json:"rule_id" form:"rule_id" binding:"required"`
		BasePrice  float64 `json:"base_price" form:"base_price" binding:"required,gt=0"`
		WeightKg   float64 `json:"weight_kg" form:"weight_kg"`
		DistanceKm float64 `json:"distance_km" form:"distance_km"`
		OrderValue float64 `json:"order_value" form:"order_value"`
		ZoneID     *uint   `json:"zone_id,omitempty" form:"zone_id"`
		DriverID   *uint   `json:"driver_id,omitempty" form:"driver_id"`
		VehicleID  *uint   `json:"vehicle_id,omitempty" form:"vehicle_id"`
		CustomerID *uint   `json:"customer_id,omitempty" form:"customer_id"`
		Timestamp  string  `json:"timestamp,omitempty" form:"timestamp"` // RFC3339
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var rule logistics.LogisticsPricingRule
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.RuleID).First(&rule).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pricing rule not found"})
		return
	}

	// Build a mock delivery call for testing
	call := &delivery.DeliveryCall{
		WeightKg:   req.WeightKg,
		DistanceKm: req.DistanceKm,
	}

	if req.ZoneID != nil {
		call.DestCityID = req.ZoneID
	}

	var customer *users.Customer
	if req.CustomerID != nil {
		var c users.Customer
		if database.DB.First(&c, *req.CustomerID).Error == nil {
			customer = &c
		}
	}

	var vehicle *logistics.LogisticsVehicle
	if req.VehicleID != nil {
		var v logistics.LogisticsVehicle
		if database.DB.First(&v, *req.VehicleID).Error == nil {
			vehicle = &v
		}
	}

	// Test rule match
	matches := rule.Matches(call, customer, vehicle)

	calculatedPrice := req.BasePrice
	if matches {
		calculatedPrice = rule.CalculatePrice(req.BasePrice)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"rule_id":          rule.ID,
			"rule_name":        rule.Name,
			"matches":          matches,
			"base_price":       req.BasePrice,
			"calculated_price": calculatedPrice,
			"multiplier":       rule.Multiplier,
			"fixed_amount":     rule.FixedAmount,
			"savings":          req.BasePrice - calculatedPrice,
		},
	})
}

// LogisticPricingRuleCalculate calculates price using all applicable rules.
func LogisticPricingRuleCalculate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		BasePrice  float64 `json:"base_price" form:"base_price" binding:"required,gt=0"`
		WeightKg   float64 `json:"weight_kg" form:"weight_kg"`
		DistanceKm float64 `json:"distance_km" form:"distance_km"`
		OrderValue float64 `json:"order_value" form:"order_value"`
		ZoneID     *uint   `json:"zone_id,omitempty" form:"zone_id"`
		DriverID   *uint   `json:"driver_id,omitempty" form:"driver_id"`
		VehicleID  *uint   `json:"vehicle_id,omitempty" form:"vehicle_id"`
		CustomerID *uint   `json:"customer_id,omitempty" form:"customer_id"`
		Timestamp  string  `json:"timestamp,omitempty" form:"timestamp"` // RFC3339
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get all active rules for this business, ordered by priority
	var rules []logistics.LogisticsPricingRule
	now := time.Now()
	database.DB.Where("business_id = ? AND status = ? AND (valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)",
		businessID, logistics.PricingRuleStatusActive, now, now).
		Order("priority DESC, created_at ASC").
		Find(&rules)

	call := &delivery.DeliveryCall{
		WeightKg:   req.WeightKg,
		DistanceKm: req.DistanceKm,
	}

	var customer *users.Customer
	if req.CustomerID != nil {
		var c users.Customer
		if database.DB.First(&c, *req.CustomerID).Error == nil {
			customer = &c
		}
	}

	var vehicle *logistics.LogisticsVehicle
	if req.VehicleID != nil {
		var v logistics.LogisticsVehicle
		if database.DB.First(&v, *req.VehicleID).Error == nil {
			vehicle = &v
		}
	}

	var matchedRules []gin.H
	finalPrice := req.BasePrice

	for _, rule := range rules {
		if rule.Matches(call, customer, vehicle) {
			prevPrice := finalPrice
			finalPrice = rule.CalculatePrice(finalPrice)
			matchedRules = append(matchedRules, gin.H{
				"rule_id":      rule.ID,
				"rule_name":    rule.Name,
				"rule_type":    rule.Type,
				"multiplier":   rule.Multiplier,
				"fixed_amount": rule.FixedAmount,
				"price_before": prevPrice,
				"price_after":  finalPrice,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"base_price":    req.BasePrice,
			"final_price":   finalPrice,
			"total_change":  finalPrice - req.BasePrice,
			"matched_rules": matchedRules,
			"rules_applied": len(matchedRules),
		},
	})
}

// LogisticPricingRuleStats returns pricing rule statistics.
func LogisticPricingRuleStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var stats struct {
		TotalRules  int64          `json:"total_rules"`
		ActiveRules int64          `json:"active_rules"`
		ByType      map[string]int `json:"by_type"`
		ByStatus    map[string]int `json:"by_status"`
	}

	database.DB.Model(&logistics.LogisticsPricingRule{}).
		Where("business_id = ?", businessID).
		Count(&stats.TotalRules)

	database.DB.Model(&logistics.LogisticsPricingRule{}).
		Where("business_id = ? AND status = ?", businessID, logistics.PricingRuleStatusActive).
		Count(&stats.ActiveRules)

	var typeStats []struct {
		Type  logistics.PricingRuleType `json:"type"`
		Count int                       `json:"count"`
	}
	database.DB.Model(&logistics.LogisticsPricingRule{}).
		Select("type, COUNT(*) as count").
		Where("business_id = ?", businessID).
		Group("type").
		Scan(&typeStats)
	stats.ByType = make(map[string]int)
	for _, ts := range typeStats {
		stats.ByType[string(ts.Type)] = ts.Count
	}

	var statusStats []struct {
		Status logistics.PricingRuleStatus `json:"status"`
		Count  int                         `json:"count"`
	}
	database.DB.Model(&logistics.LogisticsPricingRule{}).
		Select("status, COUNT(*) as count").
		Where("business_id = ?", businessID).
		Group("status").
		Scan(&statusStats)
	stats.ByStatus = make(map[string]int)
	for _, ss := range statusStats {
		stats.ByStatus[string(ss.Status)] = ss.Count
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}
