package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/vendors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Dashboard & Analytics
// ---------------------------------------------------------------

// PharmacyDashboard returns the analytics snapshot for the pharmacy dashboard.
func PharmacyDashboard(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var stats vendors.VendorDashboardStats
	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	todayEnd := todayStart.Add(24 * time.Hour)

	// Total orders
	database.DB.Model(&orders.Order{}).Where("business_id = ?", businessID).Count(&stats.TotalOrders)

	// Pending orders
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status IN ?", businessID, []orders.OrderStatus{orders.StatusPending, orders.StatusConfirmed, orders.StatusPreparing}).Count(&stats.PendingOrders)

	// Completed orders
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusCompleted).Count(&stats.CompletedOrders)

	// Cancelled orders
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusCancelled).Count(&stats.CancelledOrders)

	// Total revenue
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusCompleted).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.TotalRevenue)

	// Total commission (from earnings)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ?", businessID).
		Select("COALESCE(SUM(commission), 0)").Scan(&stats.TotalCommission)

	// Net earnings
	stats.NetEarnings = stats.TotalRevenue - stats.TotalCommission

	// Available balance (payable earnings)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&stats.AvailableBalance)

	// Total products
	database.DB.Model(&products.Product{}).Where("business_id = ?", businessID).Count(&stats.TotalProducts)

	// Active products
	database.DB.Model(&products.Product{}).Where("business_id = ? AND is_active = ?", businessID, true).Count(&stats.ActiveProducts)

	// Low stock products
	database.DB.Model(&products.Product{}).
		Where("business_id = ? AND min_stock_alert > 0 AND stock_quantity <= min_stock_alert AND is_active = ?", businessID, true).
		Count(&stats.LowStockProducts)

	// Total reviews (approved)
	database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ? AND is_approved = ? AND is_verified = ?", businessID, true, true).
		Count(&stats.TotalReviews)

	// Average rating
	database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ? AND is_approved = ? AND is_verified = ?", businessID, true, true).
		Select("COALESCE(AVG(rating), 0)").Scan(&stats.AverageRating)

	// Orders today
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, todayStart, todayEnd).
		Count(&stats.OrdersToday)

	// Revenue today
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, orders.StatusCompleted, todayStart, todayEnd).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.RevenueToday)

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// PharmacySalesTrend returns sales trend data for the dashboard chart.
func PharmacySalesTrend(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	days := 30
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		if d, err := strconv.Atoi(raw); err == nil && d > 0 && d <= 365 {
			days = d
		}
	}

	now := time.Now().UTC()
	startDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -days+1)

	type dailyStat struct {
		Date          string  `json:"date"`
		Orders        int64   `json:"orders"`
		Revenue       float64 `json:"revenue"`
		AvgOrderValue float64 `json:"avg_order_value"`
	}

	var results []dailyStat
	for i := 0; i < days; i++ {
		dayStart := startDate.AddDate(0, 0, i)
		dayEnd := dayStart.Add(24 * time.Hour)

		var orderCount int64
		var revenue float64
		database.DB.Model(&orders.Order{}).
			Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, orders.StatusCompleted, dayStart, dayEnd).
			Count(&orderCount)
		database.DB.Model(&orders.Order{}).
			Where("business_id = ? AND status = ? AND created_at >= ? AND created_at < ?", businessID, orders.StatusCompleted, dayStart, dayEnd).
			Select("COALESCE(SUM(total_amount), 0)").Scan(&revenue)

		avgOrderValue := 0.0
		if orderCount > 0 {
			avgOrderValue = revenue / float64(orderCount)
		}

		results = append(results, dailyStat{
			Date:          dayStart.Format("2006-01-02"),
			Orders:        orderCount,
			Revenue:       revenue,
			AvgOrderValue: avgOrderValue,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": results})
}
