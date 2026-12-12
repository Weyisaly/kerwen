package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// ---------------------------------------------------------------
// Logistics Analytics & Reporting
// ---------------------------------------------------------------

// LogisticAnalyticsOverview returns a comprehensive analytics overview for the dashboard.
func LogisticAnalyticsOverview(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Parse period
	period := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("period", "DAILY")))
	if period == "" {
		period = "DAILY"
	}

	// Parse date range
	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date format (YYYY-MM-DD)"})
			return
		}
	} else {
		// Default: last 30 days
		from = now.AddDate(0, 0, -30)
	}

	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date format (YYYY-MM-DD)"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	// Build base query for deliveries
	baseQuery := database.DB.Model(&delivery.DeliveryCall{}).Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to)

	// Get core metrics
	var overview struct {
		Period struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"period"`

		// Delivery metrics
		TotalOrders     int64   `json:"total_orders"`
		CompletedOrders int64   `json:"completed_orders"`
		FailedOrders    int64   `json:"failed_orders"`
		CancelledOrders int64   `json:"cancelled_orders"`
		CompletionRate  float64 `json:"completion_rate"`
		FailureRate     float64 `json:"failure_rate"`

		// Financial metrics
		TotalRevenue    float64 `json:"total_revenue"`
		TotalCommission float64 `json:"total_commission"`
		NetRevenue      float64 `json:"net_revenue"`
		AvgOrderValue   float64 `json:"avg_order_value"`
		NetMargin       float64 `json:"net_margin"`

		// Operational metrics
		AvgDeliveryTimeMin float64 `json:"avg_delivery_time_min"`
		AvgDistanceKm      float64 `json:"avg_distance_km"`

		// Customer metrics
		UniqueCustomers int64   `json:"unique_customers"`
		NewCustomers    int64   `json:"new_customers"`
		RepeatCustomers int64   `json:"repeat_customers"`
		RetentionRate   float64 `json:"retention_rate"`

		// Fleet metrics
		ActiveDrivers  int64 `json:"active_drivers"`
		ActiveVehicles int64 `json:"active_vehicles"`
	}

	overview.Period.From = from.Format("2006-01-02")
	overview.Period.To = to.Format("2006-01-02")

	// Total orders
	baseQuery.Count(&overview.TotalOrders)

	// Completed orders
	baseQuery.Where("status = ?", delivery.DeliveryCallStatusCompleted).Count(&overview.CompletedOrders)

	// Failed orders
	baseQuery.Where("status = ?", delivery.DeliveryCallStatusFailed).Count(&overview.FailedOrders)

	// Cancelled orders
	baseQuery.Where("status = ?", delivery.DeliveryCallStatusCancelled).Count(&overview.CancelledOrders)

	// Completion rate
	if overview.TotalOrders > 0 {
		overview.CompletionRate = float64(overview.CompletedOrders) / float64(overview.TotalOrders) * 100
		overview.FailureRate = float64(overview.FailedOrders) / float64(overview.TotalOrders) * 100
	}

	// Revenue metrics
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, delivery.DeliveryCallStatusCompleted, from, to).
		Select("COALESCE(SUM(delivery_fee), 0)").Scan(&overview.TotalRevenue)

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, delivery.DeliveryCallStatusCompleted, from, to).
		Select("COALESCE(SUM(platform_commission), 0)").Scan(&overview.TotalCommission)

	overview.NetRevenue = overview.TotalRevenue - overview.TotalCommission

	if overview.CompletedOrders > 0 {
		overview.AvgOrderValue = overview.TotalRevenue / float64(overview.CompletedOrders)
	}
	if overview.TotalRevenue > 0 {
		overview.NetMargin = overview.NetRevenue / overview.TotalRevenue * 100
	}

	// Avg delivery time
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, delivery.DeliveryCallStatusCompleted, from, to).
		Select("COALESCE(AVG(EXTRACT(EPOCH FROM (completed_at - accepted_at))/60), 0)").Scan(&overview.AvgDeliveryTimeMin)

	// Avg distance
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, delivery.DeliveryCallStatusCompleted, from, to).
		Select("COALESCE(AVG(distance_km), 0)").Scan(&overview.AvgDistanceKm)

	// Customer metrics
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to).
		Distinct("customer_id").
		Where("customer_id IS NOT NULL").
		Count(&overview.UniqueCustomers)

	// New customers (first order in period)
	var newCustomers int64
	database.DB.Raw(`
		SELECT COUNT(DISTINCT customer_id)
		FROM delivery_calls
		WHERE business_id = ? AND customer_id IS NOT NULL
		AND created_at >= ? AND created_at < ?
		AND customer_id NOT IN (
			SELECT DISTINCT customer_id FROM delivery_calls
			WHERE business_id = ? AND customer_id IS NOT NULL
			AND created_at < ?
		)
	`, businessID, from, to, businessID, from).Scan(&newCustomers)
	overview.NewCustomers = newCustomers
	overview.RepeatCustomers = overview.UniqueCustomers - overview.NewCustomers

	if overview.UniqueCustomers > 0 {
		overview.RetentionRate = float64(overview.RepeatCustomers) / float64(overview.UniqueCustomers) * 100
	}

	// Active drivers
	database.DB.Model(&users.DeliveryAgent{}).
		Where("business_id = ? AND is_available = ?", businessID, true).
		Count(&overview.ActiveDrivers)

	// Active vehicles
	database.DB.Model(&logistics.LogisticsVehicle{}).
		Where("business_id = ? AND status = ?", businessID, logistics.VehicleStatusActive).
		Count(&overview.ActiveVehicles)

	// Set computed fields
	if overview.CompletedOrders > 0 {
		overview.AvgOrderValue = overview.TotalRevenue / float64(overview.CompletedOrders)
	}
	if overview.TotalRevenue > 0 {
		overview.NetMargin = overview.NetRevenue / overview.TotalRevenue * 100
	}
	if overview.UniqueCustomers > 0 {
		overview.RetentionRate = float64(overview.RepeatCustomers) / float64(overview.UniqueCustomers) * 100
	}

	c.JSON(http.StatusOK, gin.H{"data": overview})
}

// LogisticAnalyticsTimeSeries returns time-series data for charts.
func LogisticAnalyticsTimeSeries(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Parse parameters
	metric := strings.TrimSpace(c.Query("metric"))
	if metric == "" {
		metric = "orders"
	}

	interval := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("interval", "DAY")))
	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = now.AddDate(0, 0, -30)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	// Determine date truncation
	trunc := "DAY"
	switch interval {
	case "HOUR":
		trunc = "HOUR"
	case "DAY":
		trunc = "DAY"
	case "WEEK":
		trunc = "WEEK"
	case "MONTH":
		trunc = "MONTH"
	}

	var results []struct {
		Period string  `json:"period"`
		Value  float64 `json:"value"`
		Count  int64   `json:"count,omitempty"`
	}

	query := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to)

	var selectClause string
	var groupClause string

	switch metric {
	case "orders":
		selectClause = fmt.Sprintf("DATE_TRUNC('%s', created_at) as period, COUNT(*) as value", trunc)
		groupClause = fmt.Sprintf("DATE_TRUNC('%s', created_at)", trunc)
	case "revenue":
		selectClause = fmt.Sprintf("DATE_TRUNC('%s', created_at) as period, COALESCE(SUM(delivery_fee), 0) as value", trunc)
		groupClause = fmt.Sprintf("DATE_TRUNC('%s', created_at)", trunc)
		query = query.Where("status = ?", delivery.DeliveryCallStatusCompleted)
	case "completion_rate":
		// This requires a subquery
		var results2 []struct {
			Period         string  `json:"period"`
			Total          int64   `json:"total"`
			Completed      int64   `json:"completed"`
			CompletionRate float64 `json:"value"`
		}
		database.DB.Raw(fmt.Sprintf(`
			SELECT DATE_TRUNC('%s', created_at) as period,
				COUNT(*) as total,
				SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) as completed,
				CASE WHEN COUNT(*) > 0 THEN SUM(CASE WHEN status = ? THEN 1 ELSE 0 END)::float / COUNT(*) * 100 ELSE 0 END as value
			FROM delivery_calls
			WHERE business_id = ? AND created_at >= ? AND created_at < ?
			GROUP BY DATE_TRUNC('%s', created_at)
			ORDER BY period
		`, trunc, trunc), delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, businessID, from, to).Scan(&results2)

		for _, r := range results2 {
			results = append(results, struct {
				Period string  `json:"period"`
				Value  float64 `json:"value"`
				Count  int64   `json:"count,omitempty"`
			}{Period: r.Period, Value: r.CompletionRate, Count: r.Total})
		}
		c.JSON(http.StatusOK, gin.H{"data": results})
		return
	default:
		selectClause = fmt.Sprintf("DATE_TRUNC('%s', created_at) as period, COUNT(*) as value", trunc)
		groupClause = fmt.Sprintf("DATE_TRUNC('%s', created_at)", trunc)
	}

	if metric != "completion_rate" {
		query.Select(selectClause).
			Group(groupClause).
			Order("period").
			Scan(&results)
	}

	c.JSON(http.StatusOK, gin.H{"data": results})
}

// LogisticAnalyticsTopEntities returns top performers (drivers, zones, customers, etc.)
func LogisticAnalyticsTopEntities(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	entity := strings.TrimSpace(c.Query("entity")) // drivers, zones, customers, vehicles
	if entity == "" {
		entity = "drivers"
	}

	limit := 10
	if l := strings.TrimSpace(c.Query("limit")); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 100 {
			limit = v
		}
	}

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = now.AddDate(0, 0, -30)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	var results []gin.H

	switch entity {
	case "drivers":
		type DriverStat struct {
			DriverID        uint    `json:"driver_id"`
			DriverName      string  `json:"driver_name"`
			TotalDeliveries int64   `json:"total_deliveries"`
			Completed       int64   `json:"completed"`
			Revenue         float64 `json:"revenue"`
			AvgRating       float64 `json:"avg_rating"`
		}
		var stats []DriverStat
		database.DB.Raw(`
			SELECT
				dc.driver_id as driver_id,
				da.name as driver_name,
				COUNT(*) as total_deliveries,
				SUM(CASE WHEN dc.status = ? THEN 1 ELSE 0 END) as completed,
				SUM(CASE WHEN dc.status = ? THEN dc.delivery_fee ELSE 0 END) as revenue,
				COALESCE(AVG(da.rating), 0) as avg_rating
			FROM delivery_calls dc
			LEFT JOIN delivery_agents da ON da.id = dc.driver_id
			WHERE dc.business_id = ? AND dc.driver_id IS NOT NULL AND dc.created_at >= ? AND dc.created_at < ?
			GROUP BY dc.driver_id, da.name
			ORDER BY completed DESC, revenue DESC
			LIMIT ?
		`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, businessID, from, to, limit).Scan(&stats)

		for _, s := range stats {
			results = append(results, gin.H{
				"driver_id":        s.DriverID,
				"driver_name":      s.DriverName,
				"total_deliveries": s.TotalDeliveries,
				"completed":        s.Completed,
				"revenue":          s.Revenue,
				"avg_rating":       s.AvgRating,
			})
		}

	case "zones":
		type ZoneStat struct {
			ZoneID          uint    `json:"zone_id"`
			ZoneName        string  `json:"zone_name"`
			TotalDeliveries int64   `json:"total_deliveries"`
			Completed       int64   `json:"completed"`
			Revenue         float64 `json:"revenue"`
		}
		var stats []ZoneStat
		database.DB.Raw(`
			SELECT
				dc.dest_city_id as zone_id,
				c.name as zone_name,
				COUNT(*) as total_deliveries,
				SUM(CASE WHEN dc.status = ? THEN 1 ELSE 0 END) as completed,
				SUM(CASE WHEN dc.status = ? THEN dc.delivery_fee ELSE 0 END) as revenue
			FROM delivery_calls dc
			LEFT JOIN cities c ON c.id = dc.dest_city_id
			WHERE dc.business_id = ? AND dc.dest_city_id IS NOT NULL AND dc.created_at >= ? AND dc.created_at < ?
			GROUP BY dc.dest_city_id, c.name
			ORDER BY completed DESC, revenue DESC
			LIMIT ?
		`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, businessID, from, to, limit).Scan(&stats)

		for _, s := range stats {
			results = append(results, gin.H{
				"zone_id":          s.ZoneID,
				"zone_name":        s.ZoneName,
				"total_deliveries": s.TotalDeliveries,
				"completed":        s.Completed,
				"revenue":          s.Revenue,
			})
		}

	case "customers":
		type CustomerStat struct {
			CustomerID    uint    `json:"customer_id"`
			CustomerName  string  `json:"customer_name"`
			TotalOrders   int64   `json:"total_orders"`
			TotalRevenue  float64 `json:"total_revenue"`
			AvgOrderValue float64 `json:"avg_order_value"`
		}
		var stats []CustomerStat
		database.DB.Raw(`
			SELECT
				dc.customer_id as customer_id,
				cu.name as customer_name,
				COUNT(*) as total_orders,
				SUM(CASE WHEN dc.status = ? THEN dc.delivery_fee ELSE 0 END) as total_revenue,
				AVG(CASE WHEN dc.status = ? THEN dc.delivery_fee ELSE NULL END) as avg_order_value
			FROM delivery_calls dc
			LEFT JOIN customers cu ON cu.id = dc.customer_id
			WHERE dc.business_id = ? AND dc.customer_id IS NOT NULL AND dc.created_at >= ? AND dc.created_at < ?
			GROUP BY dc.customer_id, cu.name
			ORDER BY total_revenue DESC, total_orders DESC
			LIMIT ?
		`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, businessID, from, to, limit).Scan(&stats)

		for _, s := range stats {
			results = append(results, gin.H{
				"customer_id":     s.CustomerID,
				"customer_name":   s.CustomerName,
				"total_orders":    s.TotalOrders,
				"total_revenue":   s.TotalRevenue,
				"avg_order_value": s.AvgOrderValue,
			})
		}

	case "vehicles":
		type VehicleStat struct {
			VehicleID       uint    `json:"vehicle_id"`
			Plate           string  `json:"plate"`
			TotalDistance   float64 `json:"total_distance_km"`
			TotalDeliveries int64   `json:"total_deliveries"`
			Revenue         float64 `json:"revenue"`
		}
		var stats []VehicleStat
		database.DB.Raw(`
			SELECT
				dc.vehicle_id as vehicle_id,
				lv.plate as plate,
				COALESCE(SUM(dc.distance_km), 0) as total_distance_km,
				COUNT(*) as total_deliveries,
				SUM(CASE WHEN dc.status = ? THEN dc.delivery_fee ELSE 0 END) as revenue
			FROM delivery_calls dc
			LEFT JOIN logistics_vehicles lv ON lv.id = dc.vehicle_id
			WHERE dc.business_id = ? AND dc.vehicle_id IS NOT NULL AND dc.created_at >= ? AND dc.created_at < ?
			GROUP BY dc.vehicle_id, lv.plate
			ORDER BY total_deliveries DESC, revenue DESC
			LIMIT ?
		`, delivery.DeliveryCallStatusCompleted, businessID, from, to, limit).Scan(&stats)

		for _, s := range stats {
			results = append(results, gin.H{
				"vehicle_id":        s.VehicleID,
				"plate":             s.Plate,
				"total_distance_km": s.TotalDistance,
				"total_deliveries":  s.TotalDeliveries,
				"revenue":           s.Revenue,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": results, "entity": entity, "limit": limit})
}

// LogisticAnalyticsReportGenerate generates an analytics report.
func LogisticAnalyticsReportGenerate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Name         string                 `json:"name" form:"name" binding:"required"`
		Description  string                 `json:"description,omitempty" form:"description"`
		ReportType   string                 `json:"report_type" form:"report_type" binding:"required"`   // PERFORMANCE, FINANCIAL, OPERATIONAL, CUSTOMER, FLEET
		PeriodStart  string                 `json:"period_start" form:"period_start" binding:"required"` // YYYY-MM-DD
		PeriodEnd    string                 `json:"period_end" form:"period_end" binding:"required"`
		Dimensions   []string               `json:"dimensions,omitempty" form:"dimensions"` // zone, driver, vehicle, customer, hour, day
		Metrics      []string               `json:"metrics,omitempty" form:"metrics"`
		Filters      map[string]interface{} `json:"filters,omitempty" form:"filters"`
		Format       string                 `json:"format,omitempty" form:"format"` // JSON, CSV, PDF, EXCEL
		IsRecurring  bool                   `json:"is_recurring" form:"is_recurring"`
		CronSchedule string                 `json:"cron_schedule,omitempty" form:"cron_schedule"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	periodStart, err := time.Parse("2006-01-02", req.PeriodStart)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid period_start format (YYYY-MM-DD)"})
		return
	}
	periodEnd, err := time.Parse("2006-01-02", req.PeriodEnd)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid period_end format (YYYY-MM-DD)"})
		return
	}
	periodEnd = periodEnd.Add(24 * time.Hour)

	format := logistics.ReportFormatJSON
	if req.Format != "" {
		format = logistics.ReportFormat(req.Format)
	}

	report := logistics.AnalyticsReport{
		BusinessID:   businessID,
		Name:         req.Name,
		Description:  req.Description,
		ReportType:   req.ReportType,
		PeriodStart:  periodStart,
		PeriodEnd:    periodEnd.Add(-24 * time.Hour),
		Status:       logistics.ReportStatusPending,
		Format:       format,
		IsRecurring:  req.IsRecurring,
		CronSchedule: req.CronSchedule,
	}
	if len(req.Dimensions) > 0 {
		report.Dimensions = datatypes.NewJSONType(req.Dimensions)
	}
	if len(req.Metrics) > 0 {
		metrics := make([]logistics.AnalyticsMetric, len(req.Metrics))
		for i, m := range req.Metrics {
			metrics[i] = logistics.AnalyticsMetric(m)
		}
		report.Metrics = datatypes.NewJSONType(metrics)
	}
	if req.Filters != nil {
		report.Filters = datatypes.NewJSONType(req.Filters)
	}

	if err := database.DB.Create(&report).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// For now, generate synchronously (in production, use background worker)
	go func(reportID uint) {
		generateReport(reportID)
	}(report.ID)

	c.JSON(http.StatusCreated, gin.H{"message": "report generation started", "data": report})
}

// generateReport generates the report data and saves it.
func generateReport(reportID uint) {
	var report logistics.AnalyticsReport
	if err := database.DB.First(&report, reportID).Error; err != nil {
		return
	}

	now := time.Now()
	database.DB.Model(&report).Updates(map[string]any{
		"status":     logistics.ReportStatusRunning,
		"started_at": &now,
	})

	// Generate report data based on type
	var err error

	switch report.ReportType {
	case "PERFORMANCE":
		_, err = generatePerformanceReport(report)
	case "FINANCIAL":
		_, err = generateFinancialReport(report)
	case "OPERATIONAL":
		_, err = generateOperationalReport(report)
	case "CUSTOMER":
		_, err = generateCustomerReport(report)
	case "FLEET":
		_, err = generateFleetReport(report)
	default:
		_, err = generatePerformanceReport(report)
	}

	completedAt := time.Now()
	updates := map[string]any{
		"status":       logistics.ReportStatusCompleted,
		"completed_at": &completedAt,
	}

	if err != nil {
		updates["status"] = logistics.ReportStatusFailed
		updates["error_message"] = err.Error()
	} else if report.Format == logistics.ReportFormatCSV {
		// Save CSV to file (in production, upload to S3)
		updates["file_url"] = fmt.Sprintf("/reports/%d.csv", report.ID)
	}

	database.DB.Model(&report).Updates(updates)
}

// Report generation functions
func generatePerformanceReport(report logistics.AnalyticsReport) ([]byte, error) {
	// Query delivery performance data
	var results []map[string]interface{}
	database.DB.Raw(`
		SELECT
			DATE_TRUNC('DAY', created_at) as date,
			COUNT(*) as total_orders,
			SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) as completed,
			SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) as failed,
			SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) as cancelled,
			COALESCE(SUM(CASE WHEN status = ? THEN delivery_fee ELSE 0 END), 0) as revenue,
			COALESCE(AVG(EXTRACT(EPOCH FROM (completed_at - accepted_at))/60), 0) as avg_delivery_time_min
		FROM delivery_calls
		WHERE business_id = ? AND created_at >= ? AND created_at <= ?
		GROUP BY DATE_TRUNC('DAY', created_at)
		ORDER BY date
	`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusFailed, delivery.DeliveryCallStatusCancelled, delivery.DeliveryCallStatusCompleted,
		report.BusinessID, report.PeriodStart, report.PeriodEnd).Scan(&results)

	return json.Marshal(results)
}

func generateFinancialReport(report logistics.AnalyticsReport) ([]byte, error) {
	var results []map[string]interface{}
	database.DB.Raw(`
		SELECT
			DATE_TRUNC('DAY', created_at) as date,
			COALESCE(SUM(CASE WHEN status = ? THEN delivery_fee ELSE 0 END), 0) as revenue,
			COALESCE(SUM(CASE WHEN status = ? THEN platform_commission ELSE 0 END), 0) as commission,
			COALESCE(SUM(CASE WHEN status = ? THEN agent_net_earnings ELSE 0 END), 0) as driver_earnings,
			COALESCE(SUM(CASE WHEN status = ? THEN cash_collected_from_customer ELSE 0 END), 0) as cash_collected
		FROM delivery_calls
		WHERE business_id = ? AND created_at >= ? AND created_at <= ?
		GROUP BY DATE_TRUNC('DAY', created_at)
		ORDER BY date
	`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted,
		report.BusinessID, report.PeriodStart, report.PeriodEnd).Scan(&results)

	return json.Marshal(results)
}

func generateOperationalReport(report logistics.AnalyticsReport) ([]byte, error) {
	var results []map[string]interface{}
	database.DB.Raw(`
		SELECT
			DATE_TRUNC('DAY', created_at) as date,
			COUNT(*) as total_orders,
			SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) as completed,
			AVG(CASE WHEN status = ? THEN EXTRACT(EPOCH FROM (completed_at - accepted_at))/60 END) as avg_delivery_time,
			AVG(distance_km) as avg_distance,
			COUNT(DISTINCT driver_id) as active_drivers,
			COUNT(DISTINCT vehicle_id) as active_vehicles
		FROM delivery_calls
		WHERE business_id = ? AND created_at >= ? AND created_at <= ?
		GROUP BY DATE_TRUNC('DAY', created_at)
		ORDER BY date
	`, delivery.DeliveryCallStatusCompleted, delivery.DeliveryCallStatusCompleted,
		report.BusinessID, report.PeriodStart, report.PeriodEnd).Scan(&results)

	return json.Marshal(results)
}

func generateCustomerReport(report logistics.AnalyticsReport) ([]byte, error) {
	var results []map[string]interface{}
	database.DB.Raw(`
		SELECT
			DATE_TRUNC('DAY', created_at) as date,
			COUNT(DISTINCT customer_id) as unique_customers,
			COUNT(DISTINCT CASE WHEN customer_id NOT IN (
				SELECT DISTINCT customer_id FROM delivery_calls
				WHERE business_id = ? AND customer_id IS NOT NULL AND created_at < ?
			) THEN customer_id END) as new_customers,
			COUNT(DISTINCT CASE WHEN customer_id IN (
				SELECT DISTINCT customer_id FROM delivery_calls
				WHERE business_id = ? AND customer_id IS NOT NULL AND created_at < ?
			) THEN customer_id END) as repeat_customers,
			COUNT(*) as total_orders
		FROM delivery_calls
		WHERE business_id = ? AND customer_id IS NOT NULL AND created_at >= ? AND created_at <= ?
		GROUP BY DATE_TRUNC('DAY', created_at)
		ORDER BY date
	`, report.BusinessID, report.PeriodStart, report.BusinessID, report.PeriodStart,
		report.BusinessID, report.PeriodStart, report.PeriodEnd).Scan(&results)

	return json.Marshal(results)
}

func generateFleetReport(report logistics.AnalyticsReport) ([]byte, error) {
	var results []map[string]interface{}
	database.DB.Raw(`
		SELECT
			DATE_TRUNC('DAY', dc.created_at) as date,
			COUNT(DISTINCT dc.vehicle_id) as vehicles_used,
			COUNT(DISTINCT dc.driver_id) as drivers_used,
			COALESCE(SUM(dc.distance_km), 0) as total_distance_km,
			COALESCE(AVG(dc.distance_km), 0) as avg_distance_km
		FROM delivery_calls dc
		WHERE dc.business_id = ? AND dc.created_at >= ? AND dc.created_at <= ?
		GROUP BY DATE_TRUNC('DAY', dc.created_at)
		ORDER BY date
	`, report.BusinessID, report.PeriodStart, report.PeriodEnd).Scan(&results)

	return json.Marshal(results)
}

// LogisticAnalyticsReportList returns list of reports.
func LogisticAnalyticsReportList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.AnalyticsReport{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.ReportStatus(status))
	}
	if rType := strings.TrimSpace(c.Query("type")); rType != "" {
		q = q.Where("report_type = ?", rType)
	}

	utils.RespondPaginated[logistics.AnalyticsReport](c, q, "name", "report_type", "status", "created_at")
}

// LogisticAnalyticsReportGet returns a single report.
func LogisticAnalyticsReportGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var report logistics.AnalyticsReport
	if err := database.DB.Where("business_id = ?", businessID).
		First(&report, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": report})
}

// LogisticAnalyticsReportDownload downloads a generated report file.
func LogisticAnalyticsReportDownload(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var report logistics.AnalyticsReport
	if err := database.DB.Where("business_id = ?", businessID).
		First(&report, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}

	if report.Status != logistics.ReportStatusCompleted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "report not ready for download"})
		return
	}

	// In production, serve file from S3/local storage
	// For now, regenerate and return JSON
	var data []byte
	var err error
	switch report.ReportType {
	case "PERFORMANCE":
		data, err = generatePerformanceReport(report)
	case "FINANCIAL":
		data, err = generateFinancialReport(report)
	case "OPERATIONAL":
		data, err = generateOperationalReport(report)
	case "CUSTOMER":
		data, err = generateCustomerReport(report)
	case "FLEET":
		data, err = generateFleetReport(report)
	}

	if err != nil {
		utils.InternalError(c, err)
		return
	}

	if report.Format == logistics.ReportFormatCSV {
		c.Header("Content-Type", "text/csv")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s.csv", report.Name))
		// Convert JSON to CSV
		var records []map[string]interface{}
		json.Unmarshal(data, &records)
		if len(records) > 0 {
			csvWriter := csv.NewWriter(c.Writer)
			headers := make([]string, 0)
			for k := range records[0] {
				headers = append(headers, k)
			}
			csvWriter.Write(headers)
			for _, r := range records {
				row := make([]string, len(headers))
				for i, h := range headers {
					if v, ok := r[h]; ok {
						row[i] = fmt.Sprintf("%v", v)
					}
				}
				csvWriter.Write(row)
			}
			csvWriter.Flush()
		}
		return
	}

	c.Data(http.StatusOK, "application/json", data)
}

// LogisticAnalyticsForecastCreate creates a new forecast model.
func LogisticAnalyticsForecastCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Name               string   `json:"name" form:"name" binding:"required"`
		Description        string   `json:"description,omitempty" form:"description"`
		Type               string   `json:"type" form:"type" binding:"required"` // DEMAND, DELIVERY_TIME, REVENUE, DRIVER_NEED, VEHICLE_NEED
		Algorithm          string   `json:"algorithm" form:"algorithm"`          // XGBOOST, LIGHTGBM, PROPHET, ARIMA, LSTM
		Framework          string   `json:"framework" form:"framework"`          // SKLEARN, TENSORFLOW, PYTORCH, CUSTOM
		TrainingWindowDays int      `json:"training_window_days" form:"training_window_days"`
		HorizonDays        int      `json:"horizon_days" form:"horizon_days"`
		RetrainFrequency   string   `json:"retrain_frequency" form:"retrain_frequency"` // DAILY, WEEKLY, MONTHLY
		Features           []string `json:"features" form:"features"`
		Target             string   `json:"target" form:"target" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	model := logistics.ForecastModel{
		BusinessID:         businessID,
		Name:               req.Name,
		Description:        req.Description,
		Type:               logistics.ForecastType(req.Type),
		Algorithm:          req.Algorithm,
		Framework:          req.Framework,
		TrainingWindowDays: req.TrainingWindowDays,
		HorizonDays:        req.HorizonDays,
		RetrainFrequency:   req.RetrainFrequency,
		Features:           datatypes.NewJSONType(req.Features),
		Target:             req.Target,
		Status:             logistics.ModelStatusTraining,
		Version:            "v1",
	}

	if req.TrainingWindowDays == 0 {
		model.TrainingWindowDays = 90
	}
	if model.HorizonDays == 0 {
		model.HorizonDays = 7
	}
	if model.RetrainFrequency == "" {
		model.RetrainFrequency = "WEEKLY"
	}
	if model.Algorithm == "" {
		model.Algorithm = "XGBOOST"
	}

	if err := database.DB.Create(&model).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Start training in background (placeholder)
	go func(modelID uint) {
		trainModel(modelID)
	}(model.ID)

	c.JSON(http.StatusCreated, gin.H{"message": "forecast model created, training started", "data": model})
}

// trainModel trains the ML model (placeholder).
func trainModel(modelID uint) {
	var model logistics.ForecastModel
	if err := database.DB.First(&model, modelID).Error; err != nil {
		return
	}

	// In production, this would:
	// 1. Load training data from database
	// 2. Prepare features and target
	// 3. Train model using specified algorithm/framework
	// 4. Evaluate on validation set
	// 5. Save model artifact to S3/GCS
	// 6. Update model record with metrics and status

	time.Sleep(5 * time.Second) // Simulate training

	now := time.Now()
	database.DB.Model(&model).Updates(map[string]any{
		"status":      logistics.ModelStatusReady,
		"train_mae":   2.5,
		"train_rmse":  3.2,
		"train_mape":  8.5,
		"val_mae":     3.1,
		"val_rmse":    4.0,
		"val_mape":    10.2,
		"model_path":  fmt.Sprintf("s3://models/%d/model.pkl", model.ID),
		"deployed_at": &now,
	})
}

// LogisticAnalyticsForecastList returns forecast models.
func LogisticAnalyticsForecastList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.ForecastModel{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.ModelStatus(status))
	}
	if fType := strings.TrimSpace(c.Query("type")); fType != "" {
		q = q.Where("type = ?", logistics.ForecastType(fType))
	}

	utils.RespondPaginated[logistics.ForecastModel](c, q, "name", "type", "status", "created_at")
}

// LogisticAnalyticsForecastGet returns a single forecast model.
func LogisticAnalyticsForecastGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var model logistics.ForecastModel
	if err := database.DB.Where("business_id = ?", businessID).
		First(&model, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "forecast model not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": model})
}

// LogisticAnalyticsForecastPredict generates predictions using a model.
func LogisticAnalyticsForecastPredict(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		ModelID     uint   `json:"model_id" form:"model_id" binding:"required"`
		EntityType  string `json:"entity_type" form:"entity_type"` // ZONE, DRIVER, VEHICLE, BUSINESS, GLOBAL
		EntityID    *uint  `json:"entity_id,omitempty" form:"entity_id"`
		StartDate   string `json:"start_date" form:"start_date" binding:"required"` // YYYY-MM-DD
		EndDate     string `json:"end_date" form:"end_date" binding:"required"`
		HorizonDays int    `json:"horizon_days" form:"horizon_days"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var model logistics.ForecastModel
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.ModelID).First(&model).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "forecast model not found"})
		return
	}

	if !model.IsReady() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model not ready for predictions"})
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date format"})
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date format"})
		return
	}

	horizon := model.HorizonDays
	if req.HorizonDays > 0 {
		horizon = req.HorizonDays
	}

	// Generate predictions for each day in range
	currentDate := startDate
	predictions := make([]logistics.ForecastPrediction, 0)

	for currentDate.Before(endDate) || currentDate.Equal(endDate) {
		// In production, this would call the trained model
		// For now, generate dummy predictions
		pred := logistics.ForecastPrediction{
			BusinessID:      businessID,
			ModelID:         model.ID,
			EntityType:      req.EntityType,
			EntityID:        req.EntityID,
			PredictionDate:  currentDate,
			ForecastHorizon: horizon,
			PredictedValue:  100.0 + float64(currentDate.Day())*0.5, // Dummy prediction
			LowerBound:      90.0,
			UpperBound:      110.0,
			ConfidenceLevel: 0.95,
			Features: datatypes.NewJSONType(map[string]any{
				"day_of_week": int(currentDate.Weekday()),
				"month":       int(currentDate.Month()),
			}),
		}
		predictions = append(predictions, pred)
		currentDate = currentDate.AddDate(0, 0, 1)
	}

	// Save predictions
	if err := database.DB.Create(&predictions).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update model stats
	var predCount int64
	database.DB.Model(&logistics.ForecastPrediction{}).Where("model_id = ?", model.ID).Count(&predCount)
	database.DB.Model(&model).Updates(map[string]any{
		"last_predicted_at": time.Now(),
		"prediction_count":  predCount,
	})

	c.JSON(http.StatusCreated, gin.H{"message": "predictions generated", "data": predictions})
}

// LogisticAnalyticsForecastPredictions returns predictions for a model.
func LogisticAnalyticsForecastPredictions(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	modelID := strings.TrimSpace(c.Query("model_id"))
	if modelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model_id required"})
		return
	}

	q := database.DB.Model(&logistics.ForecastPrediction{}).Where("business_id = ? AND model_id = ?", businessID, modelID)

	if entityType := strings.TrimSpace(c.Query("entity_type")); entityType != "" {
		q = q.Where("entity_type = ?", entityType)
	}
	if entityID := strings.TrimSpace(c.Query("entity_id")); entityID != "" {
		q = q.Where("entity_id = ?", entityID)
	}
	if fromStr := strings.TrimSpace(c.Query("from")); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			q = q.Where("prediction_date >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("to")); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			q = q.Where("prediction_date <= ?", t)
		}
	}

	utils.RespondPaginated[logistics.ForecastPrediction](c, q, "prediction_date", "predicted_value", "created_at")
}

// LogisticAnalyticsForecastAccuracy returns model accuracy metrics.
func LogisticAnalyticsForecastAccuracy(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	modelID := strings.TrimSpace(c.Query("model_id"))
	if modelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model_id required"})
		return
	}

	var predictions []logistics.ForecastPrediction
	database.DB.Where("business_id = ? AND model_id = ? AND actual_value IS NOT NULL", businessID, modelID).
		Order("prediction_date").Find(&predictions)

	if len(predictions) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"message": "no actual values recorded yet"}})
		return
	}

	var mae, rmse, mape float64
	withinCI := 0

	for _, p := range predictions {
		if p.ActualValue != nil {
			err := *p.ActualValue - p.PredictedValue
			if err < 0 {
				err = -err
			}
			mae += err
			rmse += err * err
			if *p.ActualValue != 0 {
				mape += (err / *p.ActualValue) * 100
			}
			if p.LowerBound <= *p.ActualValue && *p.ActualValue <= p.UpperBound {
				withinCI++
			}
		}
	}

	count := float64(len(predictions))
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"model_id":          modelID,
		"total_predictions": len(predictions),
		"with_actuals":      count,
		"mae":               mae / count,
		"rmse":              math.Sqrt(rmse / count),
		"mape":              mape / count,
		"coverage":          float64(withinCI) / count * 100,
		"confidence_level":  95.0,
	}})
}
