package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Sales & Earnings Reports
// ---------------------------------------------------------------

// VendorSalesReport returns aggregated sales data for a date range.
func VendorSalesReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	from, to, err := parseDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	type reportRow struct {
		Date       string  `json:"date"`
		Orders     int64   `json:"orders"`
		Revenue    float64 `json:"revenue"`
		Commission float64 `json:"commission"`
		Net        float64 `json:"net"`
	}

	rows, err := database.DB.Raw(`
		SELECT to_char(created_at::date, 'YYYY-MM-DD') AS date,
		       COUNT(*) AS orders,
		       COALESCE(SUM(CASE WHEN payment_status = 'PAID' THEN total_amount ELSE 0 END), 0) AS revenue
		FROM orders
		WHERE business_id = ? AND created_at >= ? AND created_at <= ?
		GROUP BY created_at::date
		ORDER BY created_at::date ASC
	`, businessID, from, to).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]reportRow, 0)
	for rows.Next() {
		var r reportRow
		if err := rows.Scan(&r.Date, &r.Orders, &r.Revenue); err != nil {
			utils.InternalError(c, err)
			return
		}
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "from": from, "to": to})
}

// VendorProductPerformanceReport returns top-selling products for the vendor.
func VendorProductPerformanceReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	from, to, err := parseDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return

	}

	limit := 20
	if raw := c.Query("limit"); raw != "" {
		if v, err := parseInt(raw); err == nil && v > 0 && v <= 100 {
			limit = v
		}
	}

	type productPerf struct {
		ProductID   uint    `json:"product_id"`
		ProductName string  `json:"product_name"`
		SKU         string  `json:"sku"`
		UnitsSold   float64 `json:"units_sold"`
		Revenue     float64 `json:"revenue"`
		OrderCount  int64   `json:"order_count"`
	}

	rows, err := database.DB.Raw(`
		SELECT p.id AS product_id,
		       p.name AS product_name,
		       p.sku AS sku,
		       COALESCE(SUM(oi.quantity), 0) AS units_sold,
		       COALESCE(SUM(oi.total_price), 0) AS revenue,
		       COUNT(DISTINCT oi.order_id) AS order_count
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		WHERE o.business_id = ? AND o.created_at >= ? AND o.created_at <= ?
		  AND o.payment_status = 'PAID'
		GROUP BY p.id, p.name, p.sku
		ORDER BY revenue DESC
		LIMIT ?
	`, businessID, from, to, limit).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]productPerf, 0)
	for rows.Next() {
		var r productPerf
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.SKU, &r.UnitsSold, &r.Revenue, &r.OrderCount); err != nil {
			utils.InternalError(c, err)
			return
		}
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "from": from, "to": to})
}

// VendorEarningsReport returns earnings ledger summary for a date range.
func VendorEarningsReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	from, to, err := parseDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	type earningRow struct {
		Type   vendorsEarningType `json:"type"`
		Status string             `json:"status"`
		Amount float64            `json:"amount"`
		Count  int64              `json:"count"`
	}

	// Note: vendorsEarningType is defined inline below for report purposes
	rows, err := database.DB.Raw(`
		SELECT type AS type,
		       status AS status,
		       COALESCE(SUM(net_amount), 0) AS amount,
		       COUNT(*) AS count
		FROM vendor_earnings
		WHERE business_id = ? AND occurred_at >= ? AND occurred_at <= ?
		GROUP BY type, status
		ORDER BY type, status
	`, businessID, from, to).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	type reportRow struct {
		Type   string  `json:"type"`
		Status string  `json:"status"`
		Amount float64 `json:"amount"`
		Count  int64   `json:"count"`
	}
	result := make([]reportRow, 0)
	for rows.Next() {
		var r reportRow
		if err := rows.Scan(&r.Type, &r.Status, &r.Amount, &r.Count); err != nil {
			utils.InternalError(c, err)
			return
		}
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "from": from, "to": to})
}

// parseDateRange extracts from/to dates from query params. Defaults to last 30 days.
func parseDateRange(c *gin.Context) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	defaultFrom := now.AddDate(0, 0, -30)

	from := defaultFrom
	to := now

	if raw := c.Query("from"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			from = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		}
	}
	if raw := c.Query("to"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			to = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.UTC)
		}
	}
	return from, to, nil
}

func parseInt(s string) (int, error) {
	var n int
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, nil
		}
		n = n*10 + int(ch-'0')
	}
	return n, nil
}

// vendorsEarningType is a local alias for report typing.
type vendorsEarningType string

// ---------------------------------------------------------------
// Market/Store Inventory Reports (Phase 1)
// ---------------------------------------------------------------

// VendorInventoryValuation returns current inventory valuation (cost & retail).
func VendorInventoryValuation(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type valuationRow struct {
		ProductID       uint    `json:"product_id"`
		ProductName     string  `json:"product_name"`
		SKU             string  `json:"sku"`
		Category        string  `json:"category"`
		StockQty        float64 `json:"stock_qty"`
		CostPrice       float64 `json:"cost_price"`
		BasePrice       float64 `json:"base_price"`
		CostValue       float64 `json:"cost_value"`   // stock * cost_price
		RetailValue     float64 `json:"retail_value"` // stock * base_price
		PotentialProfit float64 `json:"potential_profit"`
	}

	rows, err := database.DB.Raw(`
		SELECT p.id AS product_id,
		       p.name AS product_name,
		       p.sku AS sku,
		       pc.name AS category,
		       p.stock_quantity AS stock_qty,
		       COALESCE(p.cost_price, 0) AS cost_price,
		       p.base_price AS base_price,
		       (p.stock_quantity * COALESCE(p.cost_price, 0)) AS cost_value,
		       (p.stock_quantity * p.base_price) AS retail_value,
		       (p.stock_quantity * (p.base_price - COALESCE(p.cost_price, 0))) AS potential_profit
		FROM products p
		LEFT JOIN product_categories pc ON pc.id = p.category_id
		WHERE p.business_id = ? AND p.deleted_at IS NULL AND p.is_active = true
		ORDER BY cost_value DESC
	`, businessID).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]valuationRow, 0)
	var totalCost, totalRetail, totalProfit float64
	for rows.Next() {
		var r valuationRow
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.SKU, &r.Category, &r.StockQty, &r.CostPrice, &r.BasePrice, &r.CostValue, &r.RetailValue, &r.PotentialProfit); err != nil {
			utils.InternalError(c, err)
			return
		}
		totalCost += r.CostValue
		totalRetail += r.RetailValue
		totalProfit += r.PotentialProfit
		result = append(result, r)
	}

	summary := map[string]any{
		"total_cost_value":       totalCost,
		"total_retail_value":     totalRetail,
		"total_potential_profit": totalProfit,
		"product_count":          len(result),
		"margin_percent":         0.0,
	}
	if totalRetail > 0 {
		summary["margin_percent"] = (totalProfit / totalRetail) * 100
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "summary": summary})
}

// VendorStockTurnover returns inventory turnover rate per product/category.
func VendorStockTurnover(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	from, to, err := parseDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	daysInPeriod := to.Sub(from).Hours() / 24
	if daysInPeriod <= 0 {
		daysInPeriod = 30
	}

	type turnoverRow struct {
		ProductID    uint    `json:"product_id"`
		ProductName  string  `json:"product_name"`
		SKU          string  `json:"sku"`
		Category     string  `json:"category"`
		AvgStock     float64 `json:"avg_stock"`
		UnitsSold    float64 `json:"units_sold"`
		TurnoverRate float64 `json:"turnover_rate"` // units_sold / avg_stock
		DaysOfStock  float64 `json:"days_of_stock"` // avg_stock / (units_sold / days)
		Revenue      float64 `json:"revenue"`
	}

	rows, err := database.DB.Raw(`
		SELECT p.id AS product_id,
		       p.name AS product_name,
		       p.sku AS sku,
		       pc.name AS category,
		       p.stock_quantity AS avg_stock,
		       COALESCE(SUM(oi.quantity), 0) AS units_sold,
		       COALESCE(SUM(oi.total_price), 0) AS revenue
		FROM products p
		LEFT JOIN product_categories pc ON pc.id = p.category_id
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON o.id = oi.order_id AND o.business_id = ? AND o.created_at >= ? AND o.created_at <= ? AND o.payment_status = 'PAID'
		WHERE p.business_id = ? AND p.deleted_at IS NULL AND p.is_active = true
		GROUP BY p.id, p.name, p.sku, pc.name, p.stock_quantity
		HAVING COALESCE(SUM(oi.quantity), 0) > 0
		ORDER BY turnover_rate DESC
	`, businessID, from, to, businessID).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]turnoverRow, 0)
	for rows.Next() {
		var r turnoverRow
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.SKU, &r.Category, &r.AvgStock, &r.UnitsSold, &r.Revenue); err != nil {
			utils.InternalError(c, err)
			return
		}
		if r.AvgStock > 0 {
			r.TurnoverRate = r.UnitsSold / r.AvgStock
		}
		dailySales := r.UnitsSold / daysInPeriod
		if dailySales > 0 {
			r.DaysOfStock = r.AvgStock / dailySales
		} else {
			r.DaysOfStock = 999 // No sales
		}
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "from": from, "to": to, "days_in_period": daysInPeriod})
}

// VendorExpiringProducts returns perishable products expiring soon.
func VendorExpiringProductsReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	daysThreshold := 7
	if raw := c.Query("days"); raw != "" {
		if v, err := parseInt(raw); err == nil && v > 0 && v <= 30 {
			daysThreshold = v
		}
	}

	now := time.Now().UTC()
	cutoff := now.Add(time.Duration(daysThreshold) * 24 * time.Hour)

	type expiringRow struct {
		ProductID     uint      `json:"product_id"`
		ProductName   string    `json:"product_name"`
		SKU           string    `json:"sku"`
		Category      string    `json:"category"`
		StockQty      float64   `json:"stock_qty"`
		ExpiryDate    time.Time `json:"expiry_date"`
		DaysLeft      int       `json:"days_left"`
		BasePrice     float64   `json:"base_price"`
		DiscountPrice *float64  `json:"discount_price"`
		ValueAtRisk   float64   `json:"value_at_risk"`
	}

	rows, err := database.DB.Raw(`
		SELECT p.id AS product_id,
		       p.name AS product_name,
		       p.sku AS sku,
		       pc.name AS category,
		       p.stock_quantity AS stock_qty,
		       p.expiry_date,
		       p.base_price,
		       p.discount_price,
		       (p.stock_quantity * p.base_price) AS value_at_risk
		FROM products p
		LEFT JOIN product_categories pc ON pc.id = p.category_id
		WHERE p.business_id = ? 
		  AND p.is_perishable = true 
		  AND p.expiry_date IS NOT NULL 
		  AND p.expiry_date <= ? 
		  AND p.expiry_date >= ?
		  AND p.deleted_at IS NULL 
		  AND p.is_active = true
		ORDER BY p.expiry_date ASC
	`, businessID, cutoff, now).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]expiringRow, 0)
	var totalValueAtRisk float64
	for rows.Next() {
		var r expiringRow
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.SKU, &r.Category, &r.StockQty, &r.ExpiryDate, &r.BasePrice, &r.DiscountPrice, &r.ValueAtRisk); err != nil {
			utils.InternalError(c, err)
			return
		}
		r.DaysLeft = int(r.ExpiryDate.Sub(now).Hours() / 24)
		totalValueAtRisk += r.ValueAtRisk
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":                result,
		"total_products":      len(result),
		"total_value_at_risk": totalValueAtRisk,
		"days_threshold":      daysThreshold,
	})
}

// VendorReorderNeeded returns products at or below reorder point.
func VendorReorderNeededReport(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type reorderRow struct {
		ProductID     uint    `json:"product_id"`
		ProductName   string  `json:"product_name"`
		SKU           string  `json:"sku"`
		Category      string  `json:"category"`
		StockQty      float64 `json:"stock_qty"`
		ReorderPoint  float64 `json:"reorder_point"`
		ReorderQty    float64 `json:"reorder_qty"`
		SuggestedQty  float64 `json:"suggested_qty"`
		CostPrice     float64 `json:"cost_price"`
		EstimatedCost float64 `json:"estimated_cost"`
	}

	rows, err := database.DB.Raw(`
		SELECT p.id AS product_id,
		       p.name AS product_name,
		       p.sku AS sku,
		       pc.name AS category,
		       p.stock_quantity AS stock_qty,
		       p.min_stock_alert AS reorder_point,
		       GREATEST(p.min_stock_alert * 2 - p.stock_quantity, p.min_stock_alert) AS reorder_qty,
		       COALESCE(p.cost_price, 0) AS cost_price
		FROM products p
		LEFT JOIN product_categories pc ON pc.id = p.category_id
		WHERE p.business_id = ?
		  AND p.min_stock_alert > 0
		  AND p.stock_quantity <= p.min_stock_alert
		  AND p.deleted_at IS NULL
		  AND p.is_active = true
		ORDER BY (p.stock_quantity / NULLIF(p.min_stock_alert, 0)) ASC
	`, businessID).Rows()
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	defer rows.Close()

	result := make([]reorderRow, 0)
	var totalEstimatedCost float64
	for rows.Next() {
		var r reorderRow
		if err := rows.Scan(&r.ProductID, &r.ProductName, &r.SKU, &r.Category, &r.StockQty, &r.ReorderPoint, &r.ReorderQty, &r.CostPrice); err != nil {
			utils.InternalError(c, err)
			return
		}
		r.SuggestedQty = r.ReorderQty
		if r.SuggestedQty == 0 && r.ReorderPoint > 0 {
			r.SuggestedQty = r.ReorderPoint * 2
		}
		r.EstimatedCost = r.SuggestedQty * r.CostPrice
		totalEstimatedCost += r.EstimatedCost
		result = append(result, r)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":                 result,
		"total_products":       len(result),
		"total_estimated_cost": totalEstimatedCost,
	})
}
