package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/analytics"
	"caravan/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== ANALYTICS EVENTS ====================

// TrackEvent tracks a single analytics event from the client.
func TrackEvent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req analytics.AnalyticsEvent
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.CustomerID = &customerID
	req.ReceivedAt = time.Now().UTC()

	analyticsService := analytics.NewAnalyticsService(database.DB)
	if err := analyticsService.TrackEvent(&req); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "event tracked"})
}

// TrackEvents tracks multiple analytics events in batch.
func TrackEvents(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req analytics.BatchAnalyticsEvent
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.Events) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no events provided"})
		return
	}

	if len(req.Events) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "max 1000 events per batch"})
		return
	}

	now := time.Now().UTC()
	for i := range req.Events {
		req.Events[i].CustomerID = &customerID
		if req.Events[i].Timestamp.IsZero() {
			req.Events[i].Timestamp = now
		}
		req.Events[i].ReceivedAt = now
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	if err := analyticsService.TrackEvents(req.Events); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "events tracked", "count": len(req.Events)})
}

// GetEventHistory returns the customer's event history.
func GetEventHistory(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	eventTypeStr := c.Query("event_type")
	sinceStr := c.Query("since")
	untilStr := c.Query("until")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 500 {
		limit = 50
	}

	var eventType *analytics.AnalyticsEventType
	if eventTypeStr != "" {
		t := analytics.AnalyticsEventType(strings.ToUpper(eventTypeStr))
		eventType = &t
	}

	var since, until *time.Time
	if sinceStr != "" {
		if t, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = &t
		}
	}
	if untilStr != "" {
		if t, err := time.Parse(time.RFC3339, untilStr); err == nil {
			until = &t
		}
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	events, total, err := analyticsService.GetEvents(customerID, eventType, since, until, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(events))
	for _, e := range events {
		items = append(items, eventToResponse(e))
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

// GetEventCounts returns event counts grouped by type.
func GetEventCounts(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	sinceStr := c.Query("since")
	untilStr := c.Query("until")

	var since, until *time.Time
	if sinceStr != "" {
		if t, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = &t
		}
	}
	if untilStr != "" {
		if t, err := time.Parse(time.RFC3339, untilStr); err == nil {
			until = &t
		}
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	counts, err := analyticsService.GetEventCounts(customerID, since, until)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	result := make(map[string]int64)
	for k, v := range counts {
		result[string(k)] = v
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetFunnelAnalytics returns funnel conversion rates.
func GetFunnelAnalytics(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	stepsStr := c.Query("steps") // Comma-separated event types
	sinceStr := c.Query("since")
	untilStr := c.Query("until")

	if stepsStr == "" {
		// Default checkout funnel
		stepsStr = "CART_VIEW,CHECKOUT_START,CHECKOUT_STEP,CHECKOUT_COMPLETE"
	}

	stepTypes := strings.Split(stepsStr, ",")
	steps := make([]analytics.AnalyticsEventType, 0, len(stepTypes))
	for _, s := range stepTypes {
		steps = append(steps, analytics.AnalyticsEventType(strings.TrimSpace(strings.ToUpper(s))))
	}

	var since, until *time.Time
	if sinceStr != "" {
		if t, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = &t
		}
	}
	if untilStr != "" {
		if t, err := time.Parse(time.RFC3339, untilStr); err == nil {
			until = &t
		}
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	funnel, err := analyticsService.GetFunnelAnalytics(customerID, steps, since, until)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": funnel})
}

// GetRevenueAnalytics returns revenue metrics for the customer.
func GetRevenueAnalytics(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	sinceStr := c.Query("since")
	untilStr := c.Query("until")

	var since, until *time.Time
	if sinceStr != "" {
		if t, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = &t
		}
	}
	if untilStr != "" {
		if t, err := time.Parse(time.RFC3339, untilStr); err == nil {
			until = &t
		}
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	metrics, err := analyticsService.GetRevenueAnalytics(customerID, since, until)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": metrics})
}

// GetEngagementAnalytics returns engagement metrics.
func GetEngagementAnalytics(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	sinceStr := c.Query("since")
	untilStr := c.Query("until")

	var since, until *time.Time
	if sinceStr != "" {
		if t, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = &t
		}
	}
	if untilStr != "" {
		if t, err := time.Parse(time.RFC3339, untilStr); err == nil {
			until = &t
		}
	}

	analyticsService := analytics.NewAnalyticsService(database.DB)
	metrics, err := analyticsService.GetEngagementMetrics(customerID, since, until)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": metrics})
}

// GetRetentionAnalytics returns retention cohort data.
func GetRetentionAnalytics(c *gin.Context) {
	_ = middleware.GetUserID(c)

	// This would typically be for admin/viewing own cohort
	// For now, return empty
	c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
}

// GetLTVAnalytics returns lifetime value data.
func GetLTVAnalytics(c *gin.Context) {
	_ = middleware.GetUserID(c)

	// Return customer's LTV
	c.JSON(http.StatusOK, gin.H{"data": []interface{}{}})
}

// ==================== REAL-TIME ANALYTICS (Admin) ====================

// GetRealTimeMetrics returns real-time metrics (admin only).
func GetRealTimeMetrics(c *gin.Context) {
	analyticsService := analytics.NewAnalyticsService(database.DB)
	metrics, err := analyticsService.GetRealTimeMetrics()
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": metrics})
}

// ==================== SEGMENTATION ====================

// GetSegments returns all customer segments.
func GetSegments(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	segmentService := analytics.NewSegmentService(database.DB)
	segments, total, err := segmentService.ListSegments(page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(segments))
	for _, s := range segments {
		items = append(items, segmentToResponse(s))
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

// GetSegment returns a specific segment.
func GetSegment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid segment id"})
		return
	}

	segmentService := analytics.NewSegmentService(database.DB)
	segment, err := segmentService.GetSegment(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "segment not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": segmentToResponse(*segment)})
}

// ComputeSegmentMembers computes and returns member count for a segment.
func ComputeSegmentMembers(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid segment id"})
		return
	}

	segmentService := analytics.NewSegmentService(database.DB)
	count, err := segmentService.ComputeSegmentMembers(uint(id))
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"member_count": count})
}

// ==================== REPORTS ====================

// GetReports returns all reports.
func GetReports(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	status := c.Query("status")

	reportService := analytics.NewReportService(database.DB)
	reports, total, err := reportService.ListReports(page, limit, status)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(reports))
	for _, r := range reports {
		items = append(items, reportToResponse(r))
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

// GetReport returns a specific report.
func GetReport(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report id"})
		return
	}

	reportService := analytics.NewReportService(database.DB)
	report, err := reportService.GetReport(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": reportToResponse(*report)})
}

// RunReport manually triggers a report generation.
func RunReport(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report id"})
		return
	}

	reportService := analytics.NewReportService(database.DB)
	if err := reportService.RunReport(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "report generation started"})
}

// ==================== RESPONSE HELPERS ====================

func eventToResponse(e analytics.AnalyticsEvent) gin.H {
	return gin.H{
		"id":               e.ID,
		"event_type":       string(e.EventType),
		"event_name":       e.EventName,
		"entity_type":      e.EntityType,
		"entity_id":        e.EntityID,
		"properties":       e.Properties.Data(),
		"platform":         e.Platform,
		"app_version":      e.AppVersion,
		"timestamp":        e.Timestamp,
		"received_at":      e.ReceivedAt,
	}
}

func segmentToResponse(s analytics.CustomerSegment) gin.H {
	return gin.H{
		"id":              s.ID,
		"name":            s.Name,
		"description":     s.Description,
		"rules":           s.Rules.Data(),
		"member_count":    s.MemberCount,
		"last_computed":   s.LastComputed,
		"is_active":       s.IsActive,
		"created_at":      s.CreatedAt,
	}
}

func reportToResponse(r analytics.Report) gin.H {
	return gin.H{
		"id":              r.ID,
		"name":            r.Name,
		"description":     r.Description,
		"type":            r.Type,
		"format":          r.Format,
		"parameters":      r.Parameters.Data(),
		"schedule":        r.Schedule,
		"last_run_at":     r.LastRunAt,
		"next_run_at":     r.NextRunAt,
		"status":          r.Status,
		"error_message":   r.ErrorMessage,
		"result_url":      r.ResultURL,
		"row_count":       r.RowCount,
		"created_at":      r.CreatedAt,
	}
}