package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/models/system"
	"caravan/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type ipThreatStat struct {
	ClientIP           string    `json:"client_ip"`
	TotalRequests      int64     `json:"total_requests"`
	DistinctPaths      int64     `json:"distinct_paths"`
	Error404Count      int64     `json:"error_404_count,omitempty"`
	AuthErrorCount     int64     `json:"auth_error_count,omitempty"`
	RateLimit429Count  int64     `json:"rate_limit_429_count,omitempty"`
	ServerError5xx     int64     `json:"server_error_5xx_count,omitempty"`
	AvgLatencyMS       float64   `json:"avg_latency_ms,omitempty"`
	RequestsPerMinute  float64   `json:"requests_per_minute,omitempty"`
	LastSeenAt         time.Time `json:"last_seen_at"`
}

type payloadProbeItem struct {
	ID             uint      `json:"id"`
	ClientIP       string    `json:"client_ip"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	ResponseStatus int       `json:"status_code"`
	UserAgent      string    `json:"user_agent"`
	AttackVector   string    `json:"attack_vector"`
	CreatedAt      time.Time `json:"created_at"`
}

type suspiciousUAStat struct {
	UserAgent     string `json:"user_agent"`
	TotalRequests int64  `json:"total_requests"`
	UniqueIPs     int64  `json:"unique_ips"`
	Error404Count int64  `json:"error_404_count"`
}

type otpAbuseStat struct {
	PhoneNumber string    `json:"phone_number"`
	Attempts    int64     `json:"attempts"`
	LastSentAt  time.Time `json:"last_sent_at"`
}

type trafficSpikeBucket struct {
	Bucket        time.Time `json:"bucket"`
	TotalRequests int64     `json:"total_requests"`
	UniqueIPs     int64     `json:"unique_ips"`
	Error4xx5xx   int64     `json:"error_4xx_5xx"`
}

// GetSystemSecurityOverview analyzes activity_logs and active_otps for potential
// DDoS floods, 404 directory/path scanning, auth brute-force, OTP bombing,
// SQLi/XSS/traversal probes, 5xx fuzzing, and automated scanner user-agents.
//
// Query params:
//   - window_minutes (default 60, max 10080): lookback window in minutes
//   - ddos_threshold (default 100): min requests from a single IP to flag as DDoS suspect
//   - scan_threshold (default 10): min 404 errors from a single IP to flag as scanner
//   - auth_fail_threshold (default 5): min 401/403/429 responses from a single IP
//   - limit (default 20, max 100): max rows per threat list
func GetSystemSecurityOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	windowMins, _ := strconv.Atoi(c.DefaultQuery("window_minutes", "60"))
	if windowMins < 1 || windowMins > 10080 {
		windowMins = 60
	}
	ddosThreshold, _ := strconv.Atoi(c.DefaultQuery("ddos_threshold", "100"))
	if ddosThreshold < 2 {
		ddosThreshold = 100
	}
	scanThreshold, _ := strconv.Atoi(c.DefaultQuery("scan_threshold", "10"))
	if scanThreshold < 2 {
		scanThreshold = 10
	}
	authThreshold, _ := strconv.Atoi(c.DefaultQuery("auth_fail_threshold", "5"))
	if authThreshold < 2 {
		authThreshold = 5
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit < 1 || limit > 100 {
		limit = 20
	}

	now := time.Now().UTC()
	since := now.Add(-time.Duration(windowMins) * time.Minute)

	// 1. Overall Window Traffic & Error Summary
	var summary struct {
		TotalRequests    int64 `json:"total_requests"`
		UniqueIPs        int64 `json:"unique_ips"`
		Total404         int64 `json:"total_404"`
		Total401And403   int64 `json:"total_401_403"`
		Total429         int64 `json:"total_429"`
		Total5xx         int64 `json:"total_5xx"`
	}
	if err := database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ?", since).
		Select(`
			COUNT(*) AS total_requests,
			COUNT(DISTINCT client_ip) AS unique_ips,
			COALESCE(SUM(CASE WHEN response_status = 404 THEN 1 ELSE 0 END), 0) AS total404,
			COALESCE(SUM(CASE WHEN response_status IN (401, 403) THEN 1 ELSE 0 END), 0) AS total401_and403,
			COALESCE(SUM(CASE WHEN response_status = 429 THEN 1 ELSE 0 END), 0) AS total429,
			COALESCE(SUM(CASE WHEN response_status >= 500 THEN 1 ELSE 0 END), 0) AS total5xx
		`).Scan(&summary).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 2. DDoS / Request Flood Suspects
	var ddosSuspects []ipThreatStat
	if err := database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ? AND client_ip <> ''", since).
		Select(`
			client_ip,
			COUNT(*) AS total_requests,
			COUNT(DISTINCT path) AS distinct_paths,
			COALESCE(SUM(CASE WHEN response_status = 404 THEN 1 ELSE 0 END), 0) AS error404_count,
			COALESCE(SUM(CASE WHEN response_status IN (401, 403) THEN 1 ELSE 0 END), 0) AS auth_error_count,
			COALESCE(SUM(CASE WHEN response_status = 429 THEN 1 ELSE 0 END), 0) AS rate_limit429_count,
			COALESCE(SUM(CASE WHEN response_status >= 500 THEN 1 ELSE 0 END), 0) AS server_error5xx,
			COALESCE(AVG(latency_ms), 0) AS avg_latency_ms,
			MAX(created_at) AS last_seen_at
		`).
		Group("client_ip").
		Having("COUNT(*) >= ?", ddosThreshold).
		Order("total_requests DESC").
		Limit(limit).
		Scan(&ddosSuspects).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	for i := range ddosSuspects {
		ddosSuspects[i].AvgLatencyMS = round2(ddosSuspects[i].AvgLatencyMS)
		ddosSuspects[i].RequestsPerMinute = round2(float64(ddosSuspects[i].TotalRequests) / float64(windowMins))
	}

	// 3. Repeated 404 Path Scanners / Enumeration Suspects
	var scanner404IPs []ipThreatStat
	if err := database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ? AND response_status = 404 AND client_ip <> ''", since).
		Select(`
			client_ip,
			COUNT(*) AS total_requests,
			COUNT(*) AS error404_count,
			COUNT(DISTINCT path) AS distinct_paths,
			MAX(created_at) AS last_seen_at
		`).
		Group("client_ip").
		Having("COUNT(*) >= ?", scanThreshold).
		Order("error404_count DESC, distinct_paths DESC").
		Limit(limit).
		Scan(&scanner404IPs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 4. Brute-Force / Auth Stuffing Suspects (401 / 403 / 429)
	var bruteForceIPs []ipThreatStat
	if err := database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ? AND response_status IN (401, 403, 429) AND client_ip <> ''", since).
		Select(`
			client_ip,
			COUNT(*) AS total_requests,
			COUNT(DISTINCT path) AS distinct_paths,
			COALESCE(SUM(CASE WHEN response_status IN (401, 403) THEN 1 ELSE 0 END), 0) AS auth_error_count,
			COALESCE(SUM(CASE WHEN response_status = 429 THEN 1 ELSE 0 END), 0) AS rate_limit429_count,
			MAX(created_at) AS last_seen_at
		`).
		Group("client_ip").
		Having("COUNT(*) >= ?", authThreshold).
		Order("total_requests DESC").
		Limit(limit).
		Scan(&bruteForceIPs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 5. 5xx Fuzzing / Crash Inducers
	var serverErrorSources []ipThreatStat
	_ = database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ? AND response_status >= 500 AND client_ip <> ''", since).
		Select(`
			client_ip,
			COUNT(*) AS total_requests,
			COUNT(*) AS server_error5xx,
			COUNT(DISTINCT path) AS distinct_paths,
			MAX(created_at) AS last_seen_at
		`).
		Group("client_ip").
		Having("COUNT(*) >= 3").
		Order("server_error5xx DESC").
		Limit(limit).
		Scan(&serverErrorSources).Error

	// 6. Payload / Injection / Traversal Probes (SQLi, XSS, Path Traversal, Sensitive Files)
	var probeLogs []system.ActivityLog
	_ = database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ?", since).
		Where(`(
			path ILIKE '%..%' OR path ILIKE '%.env%' OR path ILIKE '%wp-admin%' OR path ILIKE '%wp-login%' OR path ILIKE '%phpmyadmin%' OR path ILIKE '%.git%'
			OR COALESCE(query_params::text, '') ILIKE '%union%select%' OR COALESCE(query_params::text, '') ILIKE '%<script%' OR COALESCE(query_params::text, '') ILIKE '%or 1=1%' OR COALESCE(query_params::text, '') ILIKE '%drop table%'
			OR COALESCE(request_body::text, '') ILIKE '%union%select%' OR COALESCE(request_body::text, '') ILIKE '%<script%' OR COALESCE(request_body::text, '') ILIKE '%drop table%'
		)`).
		Order("created_at DESC").
		Limit(limit).
		Find(&probeLogs).Error

	payloadProbes := make([]payloadProbeItem, 0, len(probeLogs))
	for _, l := range probeLogs {
		payloadProbes = append(payloadProbes, payloadProbeItem{
			ID:             l.ID,
			ClientIP:       l.ClientIP,
			Method:         l.Method,
			Path:           l.Path,
			ResponseStatus: l.ResponseStatus,
			UserAgent:      l.UserAgent,
			AttackVector:   classifyProbeVector(l),
			CreatedAt:      l.CreatedAt,
		})
	}

	// 7. Suspicious / Automated Scanner User-Agents
	var suspiciousUAs []suspiciousUAStat
	_ = database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ?", since).
		Where(`(
			user_agent = '' OR user_agent ILIKE '%sqlmap%' OR user_agent ILIKE '%nikto%' OR user_agent ILIKE '%nmap%'
			OR user_agent ILIKE '%masscan%' OR user_agent ILIKE '%gobuster%' OR user_agent ILIKE '%dirbuster%'
			OR user_agent ILIKE '%ffuf%' OR user_agent ILIKE '%hydra%' OR user_agent ILIKE '%nuclei%'
			OR user_agent ILIKE '%zgrab%' OR user_agent ILIKE '%python-requests%'
		)`).
		Select(`
			COALESCE(NULLIF(user_agent, ''), '<empty>') AS user_agent,
			COUNT(*) AS total_requests,
			COUNT(DISTINCT client_ip) AS unique_ips,
			COALESCE(SUM(CASE WHEN response_status = 404 THEN 1 ELSE 0 END), 0) AS error404_count
		`).
		Group("COALESCE(NULLIF(user_agent, ''), '<empty>')").
		Order("total_requests DESC").
		Limit(limit).
		Scan(&suspiciousUAs).Error

	// 8. OTP Bombing / Abuse Suspects
	var otpAbuse []otpAbuseStat
	_ = database.DB.Model(&system.ActiveOTP{}).
		Where("created_at >= ?", since).
		Select("phone_number, COUNT(*) AS attempts, MAX(created_at) AS last_sent_at").
		Group("phone_number").
		Having("COUNT(*) >= 5").
		Order("attempts DESC").
		Limit(limit).
		Scan(&otpAbuse).Error

	// 9. Per-Minute Traffic Spikes (last 60 minutes max for readability)
	var spikes []trafficSpikeBucket
	_ = database.DB.Model(&system.ActivityLog{}).
		Where("created_at >= ?", since).
		Select(`
			date_trunc('minute', created_at) AS bucket,
			COUNT(*) AS total_requests,
			COUNT(DISTINCT client_ip) AS unique_ips,
			COALESCE(SUM(CASE WHEN response_status >= 400 THEN 1 ELSE 0 END), 0) AS error4xx5xx
		`).
		Group("date_trunc('minute', created_at)").
		Order("bucket DESC").
		Limit(60).
		Scan(&spikes).Error

	// 10. Overall Risk Level
	flaggedIPSet := make(map[string]struct{})
	for _, s := range ddosSuspects {
		flaggedIPSet[s.ClientIP] = struct{}{}
	}
	for _, s := range scanner404IPs {
		flaggedIPSet[s.ClientIP] = struct{}{}
	}
	for _, s := range bruteForceIPs {
		flaggedIPSet[s.ClientIP] = struct{}{}
	}
	for _, p := range payloadProbes {
		if p.ClientIP != "" {
			flaggedIPSet[p.ClientIP] = struct{}{}
		}
	}

	riskLevel := "LOW"
	switch {
	case len(ddosSuspects) > 0 || len(payloadProbes) >= 10:
		riskLevel = "CRITICAL"
	case len(bruteForceIPs) > 0 || len(payloadProbes) > 0 || len(scanner404IPs) >= 3:
		riskLevel = "HIGH"
	case len(scanner404IPs) > 0 || len(suspiciousUAs) > 0 || len(otpAbuse) > 0 || len(serverErrorSources) > 0:
		riskLevel = "MEDIUM"
	}

	c.JSON(http.StatusOK, gin.H{
		"window_minutes": windowMins,
		"since":          since,
		"risk_level":     riskLevel,
		"thresholds": gin.H{
			"ddos_requests":     ddosThreshold,
			"scanner_404":       scanThreshold,
			"auth_fail_401_403": authThreshold,
		},
		"summary": gin.H{
			"total_requests":    summary.TotalRequests,
			"unique_ips":        summary.UniqueIPs,
			"total_404":         summary.Total404,
			"total_401_403":     summary.Total401And403,
			"total_429":         summary.Total429,
			"total_5xx":         summary.Total5xx,
			"flagged_ips_count": len(flaggedIPSet),
		},
		"ddos_suspects":          ddosSuspects,
		"scanner_404_ips":        scanner404IPs,
		"brute_force_ips":        bruteForceIPs,
		"server_error_sources":   serverErrorSources,
		"payload_probes":         payloadProbes,
		"suspicious_user_agents": suspiciousUAs,
		"otp_abuse_phones":       otpAbuse,
		"traffic_spikes":         spikes,
	})
}

func classifyProbeVector(l system.ActivityLog) string {
	lowerPath := strings.ToLower(l.Path)
	combined := lowerPath + " " + strings.ToLower(string(l.QueryParams)) + " " + strings.ToLower(string(l.RequestBody))
	switch {
	case strings.Contains(combined, "union") && strings.Contains(combined, "select"),
		strings.Contains(combined, "or 1=1"),
		strings.Contains(combined, "drop table"):
		return "SQL_INJECTION"
	case strings.Contains(combined, "<script"):
		return "XSS"
	case strings.Contains(lowerPath, ".."):
		return "PATH_TRAVERSAL"
	case strings.Contains(lowerPath, ".env") || strings.Contains(lowerPath, ".git") ||
		strings.Contains(lowerPath, "wp-admin") || strings.Contains(lowerPath, "wp-login") ||
		strings.Contains(lowerPath, "phpmyadmin"):
		return "SENSITIVE_FILE_ENUMERATION"
	default:
		return "SUSPICIOUS_PROBE"
	}
}
