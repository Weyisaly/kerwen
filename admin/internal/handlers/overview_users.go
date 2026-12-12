package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/models/location"
	"caravan/pkg/models/users"
	"caravan/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// GetCustomerOverview returns analytics for Customer accounts and related social/address entities.
func GetCustomerOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	baseCust := database.DB.Model(&users.Customer{})
	if geo.CityID != nil {
		baseCust = baseCust.Where("city_id = ?", *geo.CityID)
	} else if geo.StateID != nil {
		baseCust = baseCust.Where("city_id IN (?)", database.DB.Table("cities").Select("id").Where("state_id = ? AND deleted_at IS NULL", *geo.StateID))
	} else if geo.CountryID != nil {
		baseCust = baseCust.Where("city_id IN (?)", database.DB.Table("cities").Select("id").Where("country_id = ? AND deleted_at IS NULL", *geo.CountryID))
	}

	var counts struct {
		Total      int64 `json:"total_customers"`
		Active     int64 `json:"active_count"`
		Inactive   int64 `json:"inactive_count"`
		Verified   int64 `json:"verified_count"`
		Unverified int64 `json:"unverified_count"`
		Referred   int64 `json:"referred_count"`
	}
	if err := baseCust.Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN is_active = true THEN 1 ELSE 0 END), 0) AS active,
		COALESCE(SUM(CASE WHEN is_active = false THEN 1 ELSE 0 END), 0) AS inactive,
		COALESCE(SUM(CASE WHEN is_verified = true THEN 1 ELSE 0 END), 0) AS verified,
		COALESCE(SUM(CASE WHEN is_verified = false THEN 1 ELSE 0 END), 0) AS unverified,
		COALESCE(SUM(CASE WHEN referred_by_id IS NOT NULL THEN 1 ELSE 0 END), 0) AS referred
	`).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byGender, byLang []kvCount
	_ = baseCust.Select("COALESCE(NULLIF(gender, ''), 'UNSPECIFIED') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byGender).Error
	_ = baseCust.Select("COALESCE(NULLIF(language, ''), 'tk') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byLang).Error

	var byCity []businessCityCount
	_ = database.DB.Table("customers").
		Select("customers.city_id, COALESCE(cities.postal_code, '') AS postal_code, COALESCE(cities.name, 'Unassigned') AS city_name, COUNT(*) AS count").
		Joins("LEFT JOIN cities ON cities.id = customers.city_id AND cities.deleted_at IS NULL").
		Where("customers.deleted_at IS NULL").
		Group("customers.city_id, cities.postal_code, cities.name").
		Order("count DESC").
		Limit(limit).
		Scan(&byCity).Error

	var addrCount, deviceCount, familyCount, sharedAddrCount int64
	_ = database.DB.Model(&users.UserAddress{}).Count(&addrCount).Error
	_ = database.DB.Model(&users.CustomerDevice{}).Count(&deviceCount).Error
	_ = database.DB.Model(&users.FamilyMember{}).Count(&familyCount).Error
	_ = database.DB.Model(&users.SharedAddress{}).Count(&sharedAddrCount).Error

	type topCustomerRow struct {
		ID           uint    `json:"id"`
		Code         string  `json:"code"`
		FirstName    string  `json:"first_name"`
		LastName     string  `json:"last_name"`
		Phone        string  `json:"phone"`
		OrdersCount  int64   `json:"orders_count"`
		TotalSpent   float64 `json:"total_spent"`
		CurrencyCode string  `json:"-"`
	}
	var topCustomers []topCustomerRow
	_ = database.DB.Table("customers").
		Select(`
			customers.id, customers.code, customers.first_name, customers.last_name, customers.phone,
			COUNT(orders.id) AS orders_count,
			COALESCE(SUM(orders.total_amount), 0) AS total_spent,
			COALESCE(MAX(NULLIF(orders.currency_code, '')), 'TMT') AS currency_code
		`).
		Joins("LEFT JOIN orders ON orders.customer_id = customers.id AND orders.deleted_at IS NULL AND orders.status NOT IN ('CANCELLED','REFUNDED')").
		Where("customers.deleted_at IS NULL").
		Group("customers.id, customers.code, customers.first_name, customers.last_name, customers.phone").
		Order("orders_count DESC, total_spent DESC").
		Limit(limit).
		Scan(&topCustomers).Error
	for i := range topCustomers {
		topCustomers[i].TotalSpent = round2(conv.convert(topCustomers[i].TotalSpent, topCustomers[i].CurrencyCode))
	}

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"filters":       gin.H{"geo": geo, "limit": limit},
		"counts":        counts,
		"by_gender":     byGender,
		"by_language":   byLang,
		"by_city":       byCity,
		"related_counts": gin.H{
			"addresses":        addrCount,
			"devices":          deviceCount,
			"family_members":   familyCount,
			"shared_addresses": sharedAddrCount,
		},
		"top_customers": topCustomers,
	})
}

// GetDeliveryAgentOverview returns analytics for DeliveryAgent accounts, subscriptions, ratings, and expiring documents.
func GetDeliveryAgentOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	nearDays, _ := strconv.Atoi(c.DefaultQuery("near_expiry_days", "14"))
	if nearDays < 1 || nearDays > 365 {
		nearDays = 14
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	now := time.Now().UTC()
	nearDeadline := now.AddDate(0, 0, nearDays)

	base := geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{}))

	var counts struct {
		TotalAgents           int64 `json:"total_agents"`
		AvailableCount        int64 `json:"available_count"`
		UnavailableCount      int64 `json:"unavailable_count"`
		IndependentCount      int64 `json:"independent_count"`
		BusinessAffiliated    int64 `json:"business_affiliated_count"`
		ExpiredDocuments      int64 `json:"expired_documents_count"`
		NearExpiryDocuments   int64 `json:"near_expiry_documents_count"`
		CommissionSubCount    int64 `json:"commission_subscription_count"`
		MonthlySubCount       int64 `json:"monthly_subscription_count"`
		SalarySubCount        int64 `json:"salary_subscription_count"`
	}
	if err := base.Select(`
		COUNT(*) AS total_agents,
		COALESCE(SUM(CASE WHEN is_available = true THEN 1 ELSE 0 END), 0) AS available_count,
		COALESCE(SUM(CASE WHEN is_available = false THEN 1 ELSE 0 END), 0) AS unavailable_count,
		COALESCE(SUM(CASE WHEN business_id IS NULL THEN 1 ELSE 0 END), 0) AS independent_count,
		COALESCE(SUM(CASE WHEN business_id IS NOT NULL THEN 1 ELSE 0 END), 0) AS business_affiliated,
		COALESCE(SUM(CASE WHEN (id_card_expires_at IS NOT NULL AND id_card_expires_at < ?) OR (license_expires_at IS NOT NULL AND license_expires_at < ?) THEN 1 ELSE 0 END), 0) AS expired_documents,
		COALESCE(SUM(CASE WHEN (id_card_expires_at >= ? AND id_card_expires_at <= ?) OR (license_expires_at >= ? AND license_expires_at <= ?) THEN 1 ELSE 0 END), 0) AS near_expiry_documents,
		COALESCE(SUM(CASE WHEN COALESCE(NULLIF(subscription_type, ''), 'COMMISSION') = 'COMMISSION' THEN 1 ELSE 0 END), 0) AS commission_sub_count,
		COALESCE(SUM(CASE WHEN subscription_type = 'MONTHLY' THEN 1 ELSE 0 END), 0) AS monthly_sub_count,
		COALESCE(SUM(CASE WHEN subscription_type = 'SALARY' THEN 1 ELSE 0 END), 0) AS salary_sub_count
	`, now, now, now, nearDeadline, now, nearDeadline).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus, byVehicle []kvCount
	_ = geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{})).
		Select("COALESCE(NULLIF(status, ''), 'unknown') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byStatus).Error
	_ = geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{})).
		Select("COALESCE(NULLIF(vehicle_type, ''), 'unknown') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byVehicle).Error

	var byCountry []businessCountryCount
	_ = database.DB.Table("delivery_agents").
		Select("delivery_agents.country_id, COALESCE(countries.code, '') AS country_code, COALESCE(countries.name, 'Unassigned') AS country_name, COUNT(*) AS count").
		Joins("LEFT JOIN countries ON countries.id = delivery_agents.country_id AND countries.deleted_at IS NULL").
		Where("delivery_agents.deleted_at IS NULL").
		Group("delivery_agents.country_id, countries.code, countries.name").
		Order("count DESC").Scan(&byCountry).Error

	var byCity []businessCityCount
	_ = database.DB.Table("delivery_agents").
		Select("delivery_agents.city_id, COALESCE(cities.postal_code, '') AS postal_code, COALESCE(cities.name, 'Unassigned') AS city_name, COUNT(*) AS count").
		Joins("LEFT JOIN cities ON cities.id = delivery_agents.city_id AND cities.deleted_at IS NULL").
		Where("delivery_agents.deleted_at IS NULL").
		Group("delivery_agents.city_id, cities.postal_code, cities.name").
		Order("count DESC").Limit(limit).Scan(&byCity).Error

	var rawRatings []businessRatingBucket
	_ = geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{})).
		Select(`CASE WHEN rating <= 0 THEN 0 WHEN rating < 2 THEN 1 WHEN rating < 3 THEN 2 WHEN rating < 4 THEN 3 WHEN rating < 5 THEN 4 ELSE 5 END AS stars, COUNT(*) AS count`).
		Group("stars").Scan(&rawRatings).Error
	ratingMap := make(map[int]int64, 6)
	for _, r := range rawRatings {
		ratingMap[r.Stars] = r.Count
	}
	byRating := make([]businessRatingBucket, 0, 6)
	for s := 1; s <= 5; s++ {
		byRating = append(byRating, businessRatingBucket{Stars: s, Count: ratingMap[s]})
	}
	byRating = append(byRating, businessRatingBucket{Stars: 0, Count: ratingMap[0]})

	type salaryBucket struct {
		SalaryCurrency string
		Total          float64
	}
	var salBuckets []salaryBucket
	_ = geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{})).
		Where("subscription_type = ? AND status <> ?", "SALARY", "inactive").
		Select("COALESCE(NULLIF(salary_currency, ''), 'TMT') AS salary_currency, COALESCE(SUM(salary_amount), 0) AS total").
		Group("salary_currency").Scan(&salBuckets).Error
	var totalSalary float64
	for _, b := range salBuckets {
		totalSalary += conv.convert(b.Total, b.SalaryCurrency)
	}

	type topAgentRow struct {
		ID               uint    `json:"id"`
		Code             string  `json:"code"`
		Name             string  `json:"name"`
		VehicleType      string  `json:"vehicle_type"`
		SubscriptionType string  `json:"subscription_type"`
		Rating           float64 `json:"rating"`
		ReviewCount      int     `json:"review_count"`
		CompletedCalls   int64   `json:"completed_calls"`
	}
	var topAgents []topAgentRow
	_ = database.DB.Table("delivery_agents").
		Select(`
			delivery_agents.id, delivery_agents.code, delivery_agents.name, delivery_agents.vehicle_type,
			COALESCE(NULLIF(delivery_agents.subscription_type, ''), 'COMMISSION') AS subscription_type,
			delivery_agents.rating, delivery_agents.review_count,
			COUNT(delivery_calls.id) AS completed_calls
		`).
		Joins("LEFT JOIN delivery_calls ON delivery_calls.driver_id = delivery_agents.id AND delivery_calls.deleted_at IS NULL AND delivery_calls.status = 'completed'").
		Where("delivery_agents.deleted_at IS NULL").
		Group("delivery_agents.id, delivery_agents.code, delivery_agents.name, delivery_agents.vehicle_type, delivery_agents.subscription_type, delivery_agents.rating, delivery_agents.review_count").
		Order("completed_calls DESC, delivery_agents.rating DESC").
		Limit(limit).
		Scan(&topAgents).Error

	c.JSON(http.StatusOK, gin.H{
		"currency_code":            conv.target,
		"filters":                  gin.H{"geo": geo, "near_expiry_days": nearDays, "limit": limit},
		"counts":                   counts,
		"total_salary_obligation":  round2(totalSalary),
		"by_status":                byStatus,
		"by_vehicle_type":          byVehicle,
		"by_country":               byCountry,
		"by_city":                  byCity,
		"by_rating":                byRating,
		"top_agents":               topAgents,
	})
}

// GetBusinessBranchOverview returns analytics for BusinessBranch physical locations.
func GetBusinessBranchOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	q := database.DB.Model(&users.BusinessBranch{})
	if geo.CountryID != nil {
		q = q.Where("country_id = ?", *geo.CountryID)
	}
	if geo.StateID != nil {
		q = q.Where("state_id = ?", *geo.StateID)
	}
	if geo.CityID != nil {
		q = q.Where("city_id = ?", *geo.CityID)
	}

	var counts struct {
		TotalBranches int64 `json:"total_branches"`
		ActiveCount   int64 `json:"active_count"`
		InactiveCount int64 `json:"inactive_count"`
		MainBranches  int64 `json:"main_branches_count"`
		OpenCount     int64 `json:"open_count"`
		BusyCount     int64 `json:"busy_count"`
		HasDelivery   int64 `json:"has_delivery_count"`
		HasPickup     int64 `json:"has_pickup_count"`
		HasDineIn     int64 `json:"has_dine_in_count"`
	}
	if err := q.Select(`
		COUNT(*) AS total_branches,
		COALESCE(SUM(CASE WHEN is_active = true THEN 1 ELSE 0 END), 0) AS active_count,
		COALESCE(SUM(CASE WHEN is_active = false THEN 1 ELSE 0 END), 0) AS inactive_count,
		COALESCE(SUM(CASE WHEN is_main_branch = true THEN 1 ELSE 0 END), 0) AS main_branches,
		COALESCE(SUM(CASE WHEN is_open = true THEN 1 ELSE 0 END), 0) AS open_count,
		COALESCE(SUM(CASE WHEN is_busy = true THEN 1 ELSE 0 END), 0) AS busy_count,
		COALESCE(SUM(CASE WHEN has_delivery = true THEN 1 ELSE 0 END), 0) AS has_delivery,
		COALESCE(SUM(CASE WHEN has_pickup = true THEN 1 ELSE 0 END), 0) AS has_pickup,
		COALESCE(SUM(CASE WHEN has_dine_in = true THEN 1 ELSE 0 END), 0) AS has_dine_in
	`).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var byCountry []businessCountryCount
	_ = database.DB.Table("business_branches").
		Select("business_branches.country_id, COALESCE(countries.code, '') AS country_code, COALESCE(countries.name, 'Unassigned') AS country_name, COUNT(*) AS count").
		Joins("LEFT JOIN countries ON countries.id = business_branches.country_id AND countries.deleted_at IS NULL").
		Where("business_branches.deleted_at IS NULL").
		Group("business_branches.country_id, countries.code, countries.name").
		Order("count DESC").Scan(&byCountry).Error

	var byCity []businessCityCount
	_ = database.DB.Table("business_branches").
		Select("business_branches.city_id, COALESCE(cities.postal_code, '') AS postal_code, COALESCE(cities.name, 'Unassigned') AS city_name, COUNT(*) AS count").
		Joins("LEFT JOIN cities ON cities.id = business_branches.city_id AND cities.deleted_at IS NULL").
		Where("business_branches.deleted_at IS NULL").
		Group("business_branches.city_id, cities.postal_code, cities.name").
		Order("count DESC").Limit(15).Scan(&byCity).Error

	c.JSON(http.StatusOK, gin.H{
		"filters":    gin.H{"geo": geo},
		"counts":     counts,
		"by_country": byCountry,
		"by_city":    byCity,
	})
}

// GetBusinessEmployeeOverview returns analytics for BusinessEmployee staff, shifts, POS drawers, and payroll.
func GetBusinessEmployeeOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	var counts struct {
		TotalEmployees int64 `json:"total_employees"`
		ActiveCount    int64 `json:"active_count"`
		InactiveCount  int64 `json:"inactive_count"`
		OnShiftCount   int64 `json:"on_shift_count"`
		OnBreakCount   int64 `json:"on_break_count"`
	}
	if err := database.DB.Model(&users.BusinessEmployee{}).Select(`
		COUNT(*) AS total_employees,
		COALESCE(SUM(CASE WHEN is_active = true THEN 1 ELSE 0 END), 0) AS active_count,
		COALESCE(SUM(CASE WHEN is_active = false THEN 1 ELSE 0 END), 0) AS inactive_count,
		COALESCE(SUM(CASE WHEN is_on_shift = true THEN 1 ELSE 0 END), 0) AS on_shift_count,
		COALESCE(SUM(CASE WHEN is_on_break = true THEN 1 ELSE 0 END), 0) AS on_break_count
	`).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byRole []kvCount
	_ = database.DB.Model(&users.BusinessEmployee{}).
		Select("role AS key, COUNT(*) AS count").Group("role").Order("count DESC").Scan(&byRole).Error

	var openShifts, openDrawers, activeDevices, queuedOffline, tablesCount, stationsCount, payrollRuns int64
	var payrollTotal, drawerDiscrepancy float64
	_ = database.DB.Model(&users.EmployeeShift{}).Where("status = ?", "OPEN").Count(&openShifts).Error
	_ = database.DB.Model(&users.CashDrawerSession{}).Where("status = ?", "OPEN").Count(&openDrawers).Error
	_ = database.DB.Model(&users.EmployeeDevice{}).Where("revoked_at IS NULL").Count(&activeDevices).Error
	_ = database.DB.Model(&users.EmployeeOfflineEvent{}).Where("status = ?", "QUEUED").Count(&queuedOffline).Error
	_ = database.DB.Model(&users.DiningTable{}).Count(&tablesCount).Error
	_ = database.DB.Model(&users.KitchenStation{}).Count(&stationsCount).Error
	_ = database.DB.Model(&users.PayrollRun{}).Select("COUNT(*), COALESCE(SUM(total), 0)").Row().Scan(&payrollRuns, &payrollTotal)
	_ = database.DB.Model(&users.CashDrawerSession{}).Select("COALESCE(SUM(discrepancy), 0)").Row().Scan(&drawerDiscrepancy)

	c.JSON(http.StatusOK, gin.H{
		"counts":  counts,
		"by_role": byRole,
		"operations": gin.H{
			"open_shifts":             openShifts,
			"open_cash_drawers":       openDrawers,
			"active_pos_devices":      activeDevices,
			"queued_offline_events":   queuedOffline,
			"dining_tables_count":     tablesCount,
			"kitchen_stations_count":  stationsCount,
			"payroll_runs_count":      payrollRuns,
			"payroll_total":           round2(payrollTotal),
			"cash_drawer_discrepancy": round2(drawerDiscrepancy),
		},
	})
}

// GetAdminOverview returns analytics for platform administrators and RBAC permissions.
func GetAdminOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	var counts struct {
		TotalAdmins    int64 `json:"total_admins"`
		ActiveAdmins   int64 `json:"active_admins"`
		DisabledAdmins int64 `json:"disabled_admins"`
	}
	if err := database.DB.Model(&users.Admin{}).Select(`
		COUNT(*) AS total_admins,
		COALESCE(SUM(CASE WHEN is_active = true THEN 1 ELSE 0 END), 0) AS active_admins,
		COALESCE(SUM(CASE WHEN is_active = false THEN 1 ELSE 0 END), 0) AS disabled_admins
	`).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byAccessRole, permsByModule []kvCount
	_ = database.DB.Model(&users.Admin{}).
		Select("COALESCE(NULLIF(access_role, ''), 'admin') AS key, COUNT(*) AS count").
		Group("key").Order("count DESC").Scan(&byAccessRole).Error

	var totalPerms, activePerms int64
	_ = database.DB.Model(&users.Permission{}).Count(&totalPerms).Error
	_ = database.DB.Model(&users.Permission{}).Where("is_active = ?", true).Count(&activePerms).Error
	_ = database.DB.Model(&users.Permission{}).
		Select("module AS key, COUNT(*) AS count").
		Group("module").Order("count DESC").Scan(&permsByModule).Error

	c.JSON(http.StatusOK, gin.H{
		"counts":         counts,
		"by_access_role": byAccessRole,
		"permissions": gin.H{
			"total":     totalPerms,
			"active":    activePerms,
			"by_module": permsByModule,
		},
	})
}
