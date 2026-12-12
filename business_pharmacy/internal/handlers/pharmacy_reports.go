package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/orders"
	"caravan/pkg/models/vendors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Reports
// ---------------------------------------------------------------

// PharmacySalesReport returns a sales report for the pharmacy.
func PharmacySalesReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date format (use YYYY-MM-DD)"})
			return
		}
	} else {
		from = time.Now().UTC().AddDate(0, -1, 0) // Default: last 30 days
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date format (use YYYY-MM-DD)"})
			return
		}
		to = to.Add(24 * time.Hour) // Include end date
	} else {
		to = time.Now().UTC()
	}

	type SalesReport struct {
		Period         string  `json:"period"`
		TotalOrders    int64   `json:"total_orders"`
		Completed      int64   `json:"completed_orders"`
		Cancelled      int64   `json:"cancelled_orders"`
		Revenue        float64 `json:"revenue"`
		AvgOrder       float64 `json:"avg_order_value"`
		ByOrderType    map[string]struct {
			Orders  int64   `json:"orders"`
			Revenue float64 `json:"revenue"`
		} `json:"by_order_type"`
		ByPaymentMethod map[string]struct {
			Orders  int64   `json:"orders"`
			Revenue float64 `json:"revenue"`
		} `json:"by_payment_method"`
	}

	var report SalesReport
	report.Period = from.Format("2006-01-02") + " to " + to.Add(-24*time.Hour).Format("2006-01-02")
	report.ByOrderType = make(map[string]struct {
		Orders  int64   `json:"orders"`
		Revenue float64 `json:"revenue"`
	})
	report.ByPaymentMethod = make(map[string]struct {
		Orders  int64   `json:"orders"`
		Revenue float64 `json:"revenue"`
	})

	// Total orders
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND created_at >= ? AND created_at <= ?", businessID, from, to).
		Count(&report.TotalOrders)

	// Completed orders
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", businessID, orders.StatusCompleted, from, to).
		Count(&report.Completed)

	// Cancelled orders
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", businessID, orders.StatusCancelled, from, to).
		Count(&report.Cancelled)

	// Revenue
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", businessID, orders.StatusCompleted, from, to).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&report.Revenue)

	if report.Completed > 0 {
		report.AvgOrder = report.Revenue / float64(report.Completed)
	}

	// By order type
	type orderTypeStat struct {
		OrderType orders.OrderType `json:"order_type"`
		Count     int64            `json:"count"`
		Revenue   float64          `json:"revenue"`
	}
	var orderTypeStats []orderTypeStat
	database.DB.Model(&orders.Order{}).
		Select("order_type, COUNT(*) as count, COALESCE(SUM(total_amount), 0) as revenue").
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", businessID, orders.StatusCompleted, from, to).
		Group("order_type").
		Scan(&orderTypeStats)
	for _, stat := range orderTypeStats {
		report.ByOrderType[string(stat.OrderType)] = struct {
			Orders  int64   `json:"orders"`
			Revenue float64 `json:"revenue"`
		}{Orders: stat.Count, Revenue: stat.Revenue}
	}

	// By payment method
	type paymentMethodStat struct {
		PaymentMethod string  `json:"payment_method"`
		Count         int64   `json:"count"`
		Revenue       float64 `json:"revenue"`
	}
	var paymentStats []paymentMethodStat
	database.DB.Model(&orders.Order{}).
		Select("payment_method, COUNT(*) as count, COALESCE(SUM(total_amount), 0) as revenue").
		Where("business_id = ? AND status = ? AND created_at >= ? AND created_at <= ?", businessID, orders.StatusCompleted, from, to).
		Group("payment_method").
		Scan(&paymentStats)
	for _, stat := range paymentStats {
		report.ByPaymentMethod[stat.PaymentMethod] = struct {
			Orders  int64   `json:"orders"`
			Revenue float64 `json:"revenue"`
		}{Orders: stat.Count, Revenue: stat.Revenue}
	}

	c.JSON(http.StatusOK, gin.H{"data": report})
}

// PharmacyProductPerformanceReport returns product performance report.
func PharmacyProductPerformanceReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date format"})
			return
		}
	} else {
		from = time.Now().UTC().AddDate(0, -1, 0)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date format"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = time.Now().UTC()
	}

	type ProductPerformance struct {
		ProductID     uint    `json:"product_id"`
		ProductName   string  `json:"product_name"`
		ProductSKU    string  `json:"product_sku"`
		CategoryName  string  `json:"category_name"`
		UnitsSold     float64 `json:"units_sold"`
		Revenue       float64 `json:"revenue"`
		AvgPrice      float64 `json:"avg_price"`
		OrderCount    int64   `json:"order_count"`
	}

	var results []ProductPerformance
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			p.sku as product_sku,
			c.name as category_name,
			COALESCE(SUM(oi.quantity), 0) as units_sold,
			COALESCE(SUM(oi.total_price), 0) as revenue,
			COALESCE(AVG(oi.unit_price), 0) as avg_price,
			COUNT(DISTINCT oi.order_id) as order_count
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		LEFT JOIN product_categories c ON c.id = p.category_id
		WHERE o.business_id = ? 
			AND o.status = ? 
			AND o.created_at >= ? 
			AND o.created_at <= ?
		GROUP BY p.id, p.name, p.sku, c.name
		ORDER BY revenue DESC
	`, businessID, orders.StatusCompleted, from, to).Scan(&results)

	c.JSON(http.StatusOK, gin.H{"data": results})
}

// PharmacyEarningsReport returns earnings report.
func PharmacyEarningsReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date format"})
			return
		}
	} else {
		from = time.Now().UTC().AddDate(0, -1, 0)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date format"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = time.Now().UTC()
	}

	type EarningsReport struct {
		Period          string  `json:"period"`
		TotalEarned     float64 `json:"total_earned"`
		TotalCommission float64 `json:"total_commission"`
		NetEarnings     float64 `json:"net_earnings"`
		PendingAmount   float64 `json:"pending_amount"`
		PayableAmount   float64 `json:"payable_amount"`
		PaidAmount      float64 `json:"paid_amount"`
		ByStatus        map[string]struct {
			Amount float64 `json:"amount"`
			Count  int64   `json:"count"`
		} `json:"by_status"`
	}

	var report EarningsReport
	report.Period = from.Format("2006-01-02") + " to " + to.Add(-24*time.Hour).Format("2006-01-02")
	report.ByStatus = make(map[string]struct {
		Amount float64 `json:"amount"`
		Count  int64   `json:"count"`
	})

	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND created_at >= ? AND created_at <= ?", businessID, from, to).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&report.TotalEarned)

	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND created_at >= ? AND created_at <= ?", businessID, from, to).
		Select("COALESCE(SUM(commission), 0)").Scan(&report.TotalCommission)

	report.NetEarnings = report.TotalEarned - report.TotalCommission

	// By status
	type statusStat struct {
		Status vendors.VendorEarningStatus `json:"status"`
		Amount float64                     `json:"amount"`
		Count  int64                       `json:"count"`
	}
	var statusStats []statusStat
	database.DB.Model(&vendors.VendorEarning{}).
		Select("status, COALESCE(SUM(net_amount), 0) as amount, COUNT(*) as count").
		Where("business_id = ? AND created_at >= ? AND created_at <= ?", businessID, from, to).
		Group("status").
		Scan(&statusStats)
	for _, stat := range statusStats {
		report.ByStatus[string(stat.Status)] = struct {
			Amount float64 `json:"amount"`
			Count  int64   `json:"count"`
		}{Amount: stat.Amount, Count: stat.Count}

		switch stat.Status {
		case vendors.VendorEarningPending:
			report.PendingAmount = stat.Amount
		case vendors.VendorEarningPayable:
			report.PayableAmount = stat.Amount
		case vendors.VendorEarningPaid:
			report.PaidAmount = stat.Amount
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": report})
}

// PharmacyInventoryValuation returns inventory valuation report.
func PharmacyInventoryValuation(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type InventoryValuation struct {
		ProductID    uint    `json:"product_id"`
		ProductName  string  `json:"product_name"`
		ProductSKU   string  `json:"product_sku"`
		CategoryName string  `json:"category_name"`
		StockQty     float64 `json:"stock_quantity"`
		CostPrice    float64 `json:"cost_price"`
		Value        float64 `json:"value"`
	}

	var results []InventoryValuation
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			p.sku as product_sku,
			c.name as category_name,
			p.stock_quantity as stock_qty,
			p.cost_price as cost_price,
			(p.stock_quantity * COALESCE(p.cost_price, 0)) as value
		FROM products p
		LEFT JOIN product_categories c ON c.id = p.category_id
		WHERE p.business_id = ? AND p.is_active = ? AND p.deleted_at IS NULL
		ORDER BY value DESC
	`, businessID, true).Scan(&results)

	var totalValue float64
	for _, r := range results {
		totalValue += r.Value
	}

	c.JSON(http.StatusOK, gin.H{"data": results, "total_value": totalValue})
}

// PharmacyStockTurnover returns stock turnover report.
func PharmacyStockTurnover(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	days := 30
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		if d, err := strconv.Atoi(raw); err == nil && d > 0 {
			days = d
		}
	}

	from := time.Now().UTC().AddDate(0, 0, -days)

	type StockTurnover struct {
		ProductID     uint    `json:"product_id"`
		ProductName   string  `json:"product_name"`
		ProductSKU    string  `json:"product_sku"`
		CategoryName  string  `json:"category_name"`
		AvgStock      float64 `json:"avg_stock"`
		UnitsSold     float64 `json:"units_sold"`
		TurnoverRate  float64 `json:"turnover_rate"` // units_sold / avg_stock
		DaysOfStock   float64 `json:"days_of_stock"` // avg_stock / (units_sold / days)
	}

	var results []StockTurnover
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			p.sku as product_sku,
			c.name as category_name,
			p.stock_quantity as avg_stock,
			COALESCE(SUM(oi.quantity), 0) as units_sold,
			CASE WHEN p.stock_quantity > 0 THEN COALESCE(SUM(oi.quantity), 0) / p.stock_quantity ELSE 0 END as turnover_rate,
			CASE WHEN COALESCE(SUM(oi.quantity), 0) > 0 THEN (p.stock_quantity * ?) / COALESCE(SUM(oi.quantity), 0) ELSE 0 END as days_of_stock
		FROM products p
		LEFT JOIN product_categories c ON c.id = p.category_id
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON o.id = oi.order_id AND o.status = ? AND o.created_at >= ?
		WHERE p.business_id = ? AND p.is_active = ? AND p.deleted_at IS NULL
		GROUP BY p.id, p.name, p.sku, c.name, p.stock_quantity
		ORDER BY turnover_rate DESC
	`, days, orders.StatusCompleted, from, businessID, true).Scan(&results)

	c.JSON(http.StatusOK, gin.H{"data": results})
}