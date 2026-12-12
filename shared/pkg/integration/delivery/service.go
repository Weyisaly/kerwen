package delivery

import (
	"caravan/pkg/database"
	"caravan/pkg/models/delivery"
	"caravan/pkg/models/logistics"
	"caravan/pkg/models/users"
	"caravan/pkg/utils"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== INTEGRATION SERVICE ====================

// DeliveryIntegrationService provides cross-service delivery integration
type DeliveryIntegrationService struct {
	DB *gorm.DB
}

// NewDeliveryIntegrationService creates a new integration service
func NewDeliveryIntegrationService(db *gorm.DB) *DeliveryIntegrationService {
	return &DeliveryIntegrationService{DB: db}
}

// ==================== BUSINESS-TO-LOGISTICS INTEGRATION ====================

// AssignLogisticsBusiness assigns a logistics business to handle deliveries for a vendor
func (s *DeliveryIntegrationService) AssignLogisticsBusiness(vendorBusinessID, logisticsBusinessID uint, req map[string]interface{}) error {
	// Verify vendor business exists
	var vendor users.BusinessAccount
	if err := s.DB.First(&vendor, vendorBusinessID).Error; err != nil {
		return fmt.Errorf("vendor business not found")
	}

	// Verify logistics business exists and is active
	var logistics users.BusinessAccount
	if err := s.DB.Where("id = ? AND is_logistics = ? AND logistics_available = ?", logisticsBusinessID, true, true).First(&logistics).Error; err != nil {
		return fmt.Errorf("logistics business not found or not available")
	}

	// Create or update the relationship
	// This could be a separate table or use existing DeliveryRate with BusinessID = logisticsBusinessID
	// For now, we'll use the existing DeliveryRate model with BusinessID pointing to logistics business

	rate := delivery.DeliveryRate{
		BusinessID:      &logisticsBusinessID,
		OriginZoneID:    nil, // Platform-wide rate
		IsActive:        true,
		IsBidirectional: true,
		Priority:        0,
		Tier:            delivery.TierStandard,
		BasePrice:       0,
		DayBasePrice:    0,
		CurrencyCode:    "TMT",
	}

	// Apply any custom pricing from request
	if basePrice, ok := req["base_price"].(float64); ok {
		rate.BasePrice = basePrice
		rate.DayBasePrice = basePrice
	}
	if perKg, ok := req["price_per_kg"].(float64); ok {
		rate.PricePerKg = perKg
		rate.HasWeightPricing = true
	}
	if doorstepFee, ok := req["doorstep_fee"].(float64); ok {
		rate.DoorstepFee = doorstepFee
		rate.HasDoorstepFee = true
	}

	return s.DB.Create(&rate).Error
}

// GetLogisticsRates retrieves available logistics business rates for a vendor
func (s *DeliveryIntegrationService) GetLogisticsRates(vendorBusinessID uint) ([]map[string]interface{}, error) {
	var logisticsBusinesses []users.BusinessAccount
	if err := database.DB.Where("is_logistics = ? AND logistics_available = ? AND is_active_status = ?", true, true, true).Find(&logisticsBusinesses).Error; err != nil {
		return nil, err
	}

	rates := make([]map[string]interface{}, 0)
	for _, lb := range logisticsBusinesses {
		var ratesList []delivery.DeliveryRate
		database.DB.Where("business_id = ? AND is_active = ?", lb.ID, true).Find(&ratesList)

		for _, r := range ratesList {
			rates = append(rates, map[string]interface{}{
				"logistics_business_id":   lb.ID,
				"logistics_business_name": lb.Name,
				"rate_id":                 r.ID,
				"base_fee":                r.BasePrice,
				"per_km_fee":              0, // Not in model
				"per_kg_fee":              r.PricePerKg,
				"min_fee":                 r.DoorstepFee,
				"max_fee":                 0, // Not in model
				"free_from":               0, // Not in model
				"is_active":               r.IsActive,
				"tier":                    r.Tier,
			})
		}
	}

	return rates, nil
}

// CreateLogisticsDeliveryCall creates a delivery call using a specific logistics business
func (s *DeliveryIntegrationService) CreateLogisticsDeliveryCall(vendorBusinessID, logisticsBusinessID uint, req interface{}) (*delivery.DeliveryCall, error) {
	// Verify logistics business
	var logistics users.BusinessAccount
	if err := s.DB.Where("id = ? AND is_logistics = ? AND logistics_available = ?", logisticsBusinessID, true, true).First(&logistics).Error; err != nil {
		return nil, fmt.Errorf("logistics business not found or not available")
	}

	// Verify vendor business
	var vendor users.BusinessAccount
	if err := s.DB.First(&vendor, vendorBusinessID).Error; err != nil {
		return nil, fmt.Errorf("vendor business not found")
	}

	// Create the delivery call with logistics business as the handler
	// This would typically use the logistics business's delivery rates
	// For now, create a standard delivery call

	// Parse request
	reqMap, ok := req.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid request format")
	}

	call := delivery.DeliveryCall{
		BusinessID:      &vendorBusinessID, // The vendor who requested
		PickupLatitude:  getFloat64(reqMap, "pickup_latitude"),
		PickupLongitude: getFloat64(reqMap, "pickup_longitude"),
		Address:         getString(reqMap, "pickup_address"),
		DestLatitude:    getFloat64(reqMap, "delivery_latitude"),
		DestLongitude:   getFloat64(reqMap, "delivery_longitude"),
		DestAddress:     getString(reqMap, "delivery_address"),
		WeightKg:        getFloat64(reqMap, "package_weight"),
		DeliveryFee:     getFloat64(reqMap, "package_value"),
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     getString(reqMap, "notes"),
		CustomerName:    getString(reqMap, "customer_name"),
		CustomerPhone:   getString(reqMap, "customer_phone"),
	}

	// Try to find matching logistics business rate
	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ? AND is_active = ?", logisticsBusinessID, true).
		Order("priority DESC").First(&rate).Error; err == nil {
		call.DeliveryRateID = &rate.ID
		call.Tier = rate.Tier
	}

	if err := database.DB.Create(&call).Error; err != nil {
		return nil, err
	}

	// Publish event
	PublishCallCreated(database.DB, &call)

	return &call, nil
}

// ==================== VENDOR-TO-VENDOR DELIVERY ====================

// CreateVendorToVendorDelivery creates a delivery between two vendors
func (s *DeliveryIntegrationService) CreateVendorToVendorDelivery(fromBusinessID, toBusinessID uint, req interface{}) (*delivery.DeliveryCall, error) {
	// Verify both businesses
	var fromBiz, toBiz users.BusinessAccount
	if err := s.DB.First(&fromBiz, fromBusinessID).Error; err != nil {
		return nil, fmt.Errorf("from business not found")
	}
	if err := s.DB.First(&toBiz, toBusinessID).Error; err != nil {
		return nil, fmt.Errorf("to business not found")
	}

	reqMap, ok := req.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid request format")
	}

	call := delivery.DeliveryCall{
		BusinessID:      &fromBusinessID,
		PickupLatitude:  getFloat64(reqMap, "pickup_latitude"),
		PickupLongitude: getFloat64(reqMap, "pickup_longitude"),
		Address:         getString(reqMap, "pickup_address"),
		DestLatitude:    getFloat64(reqMap, "delivery_latitude"),
		DestLongitude:   getFloat64(reqMap, "delivery_longitude"),
		DestAddress:     getString(reqMap, "delivery_address"),
		WeightKg:        getFloat64(reqMap, "package_weight"),
		DeliveryFee:     getFloat64(reqMap, "package_value"),
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     getString(reqMap, "notes"),
		CustomerName:    getString(reqMap, "customer_name"),
		CustomerPhone:   getString(reqMap, "customer_phone"),
	}

	if err := database.DB.Create(&call).Error; err != nil {
		return nil, err
	}

	PublishCallCreated(database.DB, &call)
	return &call, nil
}

// ==================== DRIVER INTEGRATION ====================

// SyncDriverAvailability syncs driver availability from delivery agent service
func (s *DeliveryIntegrationService) SyncDriverAvailability(businessID uint) error {
	// Get drivers from delivery agent service
	var agents []users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND is_available = ?", businessID, true).Find(&agents).Error; err != nil {
		return err
	}

	// Update local driver statuses
	for _, agent := range agents {
		var driver users.DeliveryAgent
		if err := database.DB.Where("business_id = ? AND id = ?", businessID, agent.ID).First(&driver).Error; err == nil {
			driver.IsAvailable = agent.IsAvailable
			driver.Status = agent.Status
			driver.Latitude = agent.Latitude
			driver.Longitude = agent.Longitude
			driver.LastChecklistAt = agent.LastChecklistAt
			database.DB.Save(&driver)
		}
	}

	return nil
}

// AssignDriverToCall assigns a driver to a delivery call with validation
func (s *DeliveryIntegrationService) AssignDriverToCall(businessID, callID, driverID uint) error {
	// Verify call exists and belongs to business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, callID).First(&call).Error; err != nil {
		return fmt.Errorf("delivery call not found")
	}

	// Verify driver belongs to business and is available
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ? AND is_available = ?", businessID, driverID, true).First(&driver).Error; err != nil {
		return fmt.Errorf("driver not found or not available")
	}

	// Check driver's active deliveries count
	var activeCount int64
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status IN ?", driverID, []string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		Count(&activeCount)

	if activeCount >= 10 {
		return fmt.Errorf("driver has too many active deliveries")
	}

	// Assign driver
	now := time.Now().UTC()
	call.DriverID = &driverID
	call.Status = delivery.DeliveryCallStatusActive
	call.AcceptedAt = &now

	if err := database.DB.Save(&call).Error; err != nil {
		return err
	}

	// Update driver status
	driver.Status = "on_delivery"
	database.DB.Save(&driver)

	// Publish event
	PublishCallAssigned(database.DB, &call, driverID)

	return nil
}

// UnassignDriverFromCall unassigns a driver from a call
func (s *DeliveryIntegrationService) UnassignDriverFromCall(businessID, callID uint) error {
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, callID).First(&call).Error; err != nil {
		return fmt.Errorf("delivery call not found")
	}

	if call.DriverID == nil {
		return fmt.Errorf("no driver assigned to this call")
	}

	driverID := *call.DriverID
	call.DriverID = nil
	call.Status = delivery.DeliveryCallStatusAvailable
	call.AcceptedAt = nil

	if err := database.DB.Save(&call).Error; err != nil {
		return err
	}

	// Update driver status
	var driver users.DeliveryAgent
	if err := database.DB.First(&driver, driverID).Error; err == nil {
		driver.Status = "available"
		database.DB.Save(&driver)
	}

	return nil
}

// ==================== PRICING INTEGRATION ====================

// CalculateIntegratedPrice calculates delivery price using all applicable pricing rules
func (s *DeliveryIntegrationService) CalculateIntegratedPrice(req map[string]interface{}) (map[string]interface{}, error) {
	basePrice := getFloat64(req, "base_price")
	weightKg := getFloat64(req, "weight_kg")
	distanceKm := getFloat64(req, "distance_km")
	zoneID := getUintPtr(req, "zone_id")
	driverID := getUintPtr(req, "driver_id")
	vehicleID := getUintPtr(req, "vehicle_id")
	customerID := getUintPtr(req, "customer_id")

	// Get applicable pricing rules
	var rules []logistics.LogisticsPricingRule
	now := time.Now()
	database.DB.Where("business_id = ? AND status = ? AND (valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)",
		getUint(req, "business_id"), logistics.PricingRuleStatusActive, now, now).
		Order("priority DESC, created_at ASC").
		Find(&rules)

	// Build mock delivery call for rule matching
	call := &delivery.DeliveryCall{
		WeightKg:   weightKg,
		DistanceKm: distanceKm,
	}

	if zoneID != nil {
		call.DestCityID = zoneID
	}

	var customer *users.Customer
	if customerID != nil {
		var c users.Customer
		if database.DB.First(&c, *customerID).Error == nil {
			customer = &c
		}
	}

	var vehicle *logistics.LogisticsVehicle
	if vehicleID != nil {
		var v logistics.LogisticsVehicle
		if database.DB.First(&v, *vehicleID).Error == nil {
			vehicle = &v
		}
	}

	var matchedRules []map[string]interface{}
	finalPrice := basePrice

	for _, rule := range rules {
		if rule.Matches(call, customer, vehicle) {
			prevPrice := finalPrice
			finalPrice = rule.CalculatePrice(finalPrice)
			matchedRules = append(matchedRules, map[string]interface{}{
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

	// Also check logistics business rates
	if logisticsBusinessID := getUintPtr(req, "logistics_business_id"); logisticsBusinessID != nil {
		var rate delivery.DeliveryRate
		if database.DB.Where("business_id = ? AND is_active = ?", *logisticsBusinessID, true).First(&rate).Error == nil {
			// Apply logistics business rate
			// This is simplified - in production, use the rate engine
			if rate.BasePrice > 0 {
				finalPrice = rate.BasePrice
			}
		}
	}

	return map[string]interface{}{
		"base_price":    basePrice,
		"final_price":   finalPrice,
		"total_change":  finalPrice - basePrice,
		"matched_rules": matchedRules,
		"rules_applied": len(matchedRules),
	}, nil
}

// ==================== UTILITY FUNCTIONS ====================

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getFloat64(m map[string]interface{}, key string) float64 {
	if v, ok := m[key]; ok {
		switch v := v.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
	}
	return 0
}

func getUint(m map[string]interface{}, key string) uint {
	if v, ok := m[key]; ok {
		switch v := v.(type) {
		case float64:
			return uint(v)
		case int:
			return uint(v)
		case uint:
			return v
		case string:
			if u, err := strconv.ParseUint(v, 10, 64); err == nil {
				return uint(u)
			}
		}
	}
	return 0
}

func getUintPtr(m map[string]interface{}, key string) *uint {
	if v, ok := m[key]; ok {
		u := getUint(m, key)
		if u > 0 {
			return &u
		}
	}
	return nil
}

func getStringPtr(m map[string]interface{}, key string) *string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return &s
		}
	}
	return nil
}
