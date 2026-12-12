package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Dashboard & Analytics
// ---------------------------------------------------------------

// VendorDashboard returns key performance metrics for the authenticated vendor.
func VendorDashboard(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var totalOrders, pendingOrders, completedOrders, cancelledOrders int64
	var totalRevenue, totalCommission, netEarnings, availableBalance float64
	var totalProducts, activeProducts, lowStockProducts int64
	var totalReviews int64
	var avgRating float64
	var ordersToday int64
	var revenueToday float64

	database.DB.Model(&orders.Order{}).Where("business_id = ?", businessID).Count(&totalOrders)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusPending).Count(&pendingOrders)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusDelivered).Count(&completedOrders)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ?", businessID, orders.StatusCancelled).Count(&cancelledOrders)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND status = ? AND payment_status = ?", businessID, orders.StatusDelivered, orders.PaymentPaid).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&totalRevenue)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND created_at >= ?", businessID, todayStart).Count(&ordersToday)
	database.DB.Model(&orders.Order{}).Where("business_id = ? AND created_at >= ? AND payment_status = ?", businessID, todayStart, orders.PaymentPaid).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&revenueToday)

	database.DB.Model(&products.Product{}).Where("business_id = ?", businessID).Count(&totalProducts)
	database.DB.Model(&products.Product{}).Where("business_id = ? AND is_active = ? AND status = ?", businessID, true, products.ProductStatusActive).Count(&activeProducts)
	database.DB.Model(&products.Product{}).Where("business_id = ? AND min_stock_alert > 0 AND stock_quantity <= min_stock_alert", businessID).Count(&lowStockProducts)

	database.DB.Model(&feedback.Review{}).Where("business_id = ?", businessID).Count(&totalReviews)
	database.DB.Model(&feedback.Review{}).Where("business_id = ? AND is_approved = ? AND is_hidden = ?", businessID, true, false).
		Select("COALESCE(AVG(rating), 0)").Scan(&avgRating)

	// Available balance = payable earnings not yet paid out
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&availableBalance)

	// Commission totals across all earnings
	var totalCommissionRaw float64
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ?", businessID).
		Select("COALESCE(SUM(commission_amount), 0)").Scan(&totalCommissionRaw)
	totalCommission = totalCommissionRaw
	netEarnings = totalRevenue - totalCommission

	stats := vendors.VendorDashboardStats{
		TotalOrders:      totalOrders,
		PendingOrders:    pendingOrders,
		CompletedOrders:  completedOrders,
		CancelledOrders:  cancelledOrders,
		TotalRevenue:     totalRevenue,
		TotalCommission:  totalCommission,
		NetEarnings:      netEarnings,
		AvailableBalance: availableBalance,
		TotalProducts:    totalProducts,
		ActiveProducts:   activeProducts,
		LowStockProducts: lowStockProducts,
		TotalReviews:     totalReviews,
		AverageRating:    avgRating,
		OrdersToday:      ordersToday,
		RevenueToday:     revenueToday,
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// VendorSalesTrend returns daily sales totals for the last N days (default 7).
func VendorSalesTrend(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	days := 7
	if raw := c.Query("days"); raw != "" {
		if parsed, err := parseDays(raw); err == nil && parsed > 0 && parsed <= 90 {
			days = parsed
		}
	}

	type dailySale struct {
		Date    string  `json:"date"`
		Orders  int64   `json:"orders"`
		Revenue float64 `json:"revenue"`
	}

	from := time.Now().UTC().AddDate(0, 0, -(days - 1))
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)

	rows, err := database.DB.Raw(`
		SELECT to_char(created_at::date, 'YYYY-MM-DD') AS date,
		       COUNT(*) AS orders,
		       COALESCE(SUM(CASE WHEN payment_status = 'PAID' THEN total_amount ELSE 0 END), 0) AS revenue
		FROM orders
		WHERE business_id = ? AND created_at >= ?
		GROUP BY created_at::date
		ORDER BY created_at::date ASC
	`, businessID, from).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	byDate := map[string]dailySale{}
	for rows.Next() {
		var d dailySale
		if err := rows.Scan(&d.Date, &d.Orders, &d.Revenue); err != nil {
			utils.InternalError(c, err)
			return
		}
		byDate[d.Date] = d
	}

	result := make([]dailySale, 0, days)
	for i := 0; i < days; i++ {
		d := time.Now().UTC().AddDate(0, 0, -(days - 1 - i))
		key := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		if v, ok := byDate[key]; ok {
			result = append(result, v)
		} else {
			result = append(result, dailySale{Date: key})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

func parseDays(raw string) (int, error) {
	n := 0
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0, nil
		}
		n = n*10 + int(ch-'0')
	}
	return n, nil
}
