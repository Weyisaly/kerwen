package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Data Export
// ---------------------------------------------------------------

// LogisticExportDeliveries exports deliveries data to CSV/JSON.
func LogisticExportDeliveries(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	format := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("format", "CSV")))
	if format != "CSV" && format != "JSON" {
		format = "CSV"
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

	// Build query
	q := database.DB.Model(&delivery.DeliveryCall{}).Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to)

	// Apply filters
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if driverID := strings.TrimSpace(c.Query("driver_id")); driverID != "" {
		q = q.Where("driver_id = ?", driverID)
	}
	if zoneID := strings.TrimSpace(c.Query("zone_id")); zoneID != "" {
		q = q.Where("dest_city_id = ?", zoneID)
	}

	var calls []delivery.DeliveryCall
	if err := q.Preload("Driver").Preload("Business").Order("created_at DESC").Find(&calls).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if format == "JSON" {
		c.JSON(http.StatusOK, gin.H{"data": calls, "count": len(calls)})
		return
	}

	// CSV export
	filename := fmt.Sprintf("deliveries_%s_to_%s.csv", from.Format("20060102"), to.Format("20060102"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	// Write header
	headers := []string{
		"ID", "Code", "OrderID", "Status", "Tier",
		"CustomerName", "CustomerPhone", "CustomerID",
		"DriverID", "DriverName", "VehicleID", "VehiclePlate",
		"PickupAddress", "PickupLat", "PickupLng",
		"DeliveryAddress", "DeliveryLat", "DeliveryLng",
		"WeightKg", "DistanceKm", "DeliveryFee", "Currency",
		"ProofPhoto", "FailReason", "FailNote",
		"ScheduledFor", "AcceptedAt", "PickupTime", "CompletedAt", "CancelledAt",
		"CreatedAt", "UpdatedAt",
	}
	writer.Write(headers)

	for _, call := range calls {
		driverName := ""
		if call.Driver != nil {
			driverName = call.Driver.Name
		}
		vehiclePlate := ""
		// Vehicle info would need separate query or preload

		row := []string{
			fmt.Sprintf("%d", call.ID),
			call.Code,
			fmt.Sprintf("%v", call.OrderID),
			call.Status,
			string(call.Tier),
			call.CustomerName,
			call.CustomerPhone,
			fmt.Sprintf("%v", call.CustomerID),
			fmt.Sprintf("%v", call.DriverID),
			driverName,
			"", // VehicleID not in model
			vehiclePlate,
			call.Address,
			fmt.Sprintf("%.6f", call.PickupLatitude),
			fmt.Sprintf("%.6f", call.PickupLongitude),
			call.DestAddress,
			fmt.Sprintf("%.6f", call.DestLatitude),
			fmt.Sprintf("%.6f", call.DestLongitude),
			fmt.Sprintf("%.2f", call.WeightKg),
			fmt.Sprintf("%.2f", call.DistanceKm),
			fmt.Sprintf("%.2f", call.DeliveryFee),
			call.CurrencyCode,
			call.ProofPhoto,
			call.FailReason,
			call.FailNote,
			fmtTime(call.ScheduledFor),
			fmtTime(call.AcceptedAt),
			fmtTime(call.AcceptedAt), // PickupTime not in model, use AcceptedAt
			fmtTime(call.CompletedAt),
			fmtTime(call.CompletedAt), // CancelledAt not in model, use CompletedAt
			call.CreatedAt.Format(time.RFC3339),
			call.UpdatedAt.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

// LogisticExportDrivers exports drivers data.
func LogisticExportDrivers(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	format := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("format", "CSV")))
	if format != "CSV" && format != "JSON" {
		format = "CSV"
	}

	var drivers []users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).Find(&drivers).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if format == "JSON" {
		c.JSON(http.StatusOK, gin.H{"data": drivers, "count": len(drivers)})
		return
	}

	filename := fmt.Sprintf("drivers_%s.csv", time.Now().Format("20060102"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"ID", "Code", "Name", "Login", "Email", "Phone",
		"VehicleType", "VehicleNumber", "VehicleModel", "VehicleColor",
		"Status", "IsAvailable", "Rating", "ReviewCount",
		"SubscriptionType", "CommissionPercent", "SalaryAmount", "SalaryCurrency",
		"CreatedAt", "UpdatedAt",
	}
	writer.Write(headers)

	for _, d := range drivers {
		row := []string{
			fmt.Sprintf("%d", d.ID),
			d.Code,
			d.Name,
			d.Login,
			d.Email,
			d.PhoneNumber,
			d.VehicleType,
			d.VehicleNumber,
			d.VehicleModel,
			d.VehicleColor,
			d.Status,
			fmt.Sprintf("%v", d.IsAvailable),
			fmt.Sprintf("%.1f", d.Rating),
			fmt.Sprintf("%d", d.ReviewCount),
			d.SubscriptionType,
			fmt.Sprintf("%.2f", d.CommissionPercent),
			fmt.Sprintf("%.2f", d.SalaryAmount),
			d.SalaryCurrency,
			d.CreatedAt.Format(time.RFC3339),
			d.UpdatedAt.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

// LogisticExportSettlements exports settlements data.
func LogisticExportSettlements(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	format := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("format", "CSV")))
	if format != "CSV" && format != "JSON" {
		format = "CSV"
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

	var settlements []logistics.LogisticsSettlement
	q := database.DB.Model(&logistics.LogisticsSettlement{}).Where("business_id = ? AND period_start >= ? AND period_end <= ?", businessID, from, to)
	if err := q.Preload("Driver").Order("period_start DESC").Find(&settlements).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if format == "JSON" {
		c.JSON(http.StatusOK, gin.H{"data": settlements, "count": len(settlements)})
		return
	}

	filename := fmt.Sprintf("settlements_%s_to_%s.csv", from.Format("20060102"), to.Format("20060102"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"ID", "PeriodStart", "PeriodEnd", "Type", "Status",
		"DriverID", "DriverName",
		"TotalDeliveries", "Completed", "Failed", "Cancelled",
		"TotalDistanceKm", "TotalWeightKg",
		"GrossEarnings", "PlatformCommission", "CashCollected",
		"BonusAmount", "PenaltyAmount", "TipAmount", "FuelReimbursement", "OtherAdjustments",
		"NetPayout", "PayoutMethod", "PayoutReference",
		"ApprovedAt", "PaidAt",
		"CreatedAt",
	}
	writer.Write(headers)

	for _, s := range settlements {
		driverName := ""
		if s.Driver != nil {
			if d, ok := (*s.Driver).(*users.DeliveryAgent); ok {
				driverName = d.Name
			}
		}

		row := []string{
			fmt.Sprintf("%d", s.ID),
			s.PeriodStart.Format("2006-01-02"),
			s.PeriodEnd.Format("2006-01-02"),
			string(s.Type),
			string(s.Status),
			fmt.Sprintf("%d", s.DriverID),
			driverName,
			fmt.Sprintf("%d", s.TotalDeliveries),
			fmt.Sprintf("%d", s.CompletedDeliveries),
			fmt.Sprintf("%d", s.FailedDeliveries),
			fmt.Sprintf("%d", s.CancelledDeliveries),
			fmt.Sprintf("%.2f", s.TotalDistanceKm),
			fmt.Sprintf("%.2f", s.TotalWeightKg),
			fmt.Sprintf("%.2f", s.GrossEarnings),
			fmt.Sprintf("%.2f", s.PlatformCommission),
			fmt.Sprintf("%.2f", s.CashCollected),
			fmt.Sprintf("%.2f", s.BonusAmount),
			fmt.Sprintf("%.2f", s.PenaltyAmount),
			fmt.Sprintf("%.2f", s.TipAmount),
			fmt.Sprintf("%.2f", s.FuelReimbursement),
			fmt.Sprintf("%.2f", s.OtherAdjustments),
			fmt.Sprintf("%.2f", s.NetPayout),
			s.PayoutMethod,
			s.PayoutReference,
			fmtTime(s.ApprovedAt),
			fmtTime(s.PaidAt),
			s.CreatedAt.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

// LogisticExportFleet exports fleet/vehicle data.
func LogisticExportFleet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	format := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("format", "CSV")))
	if format != "CSV" && format != "JSON" {
		format = "CSV"
	}

	var vehicles []logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).Find(&vehicles).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if format == "JSON" {
		c.JSON(http.StatusOK, gin.H{"data": vehicles, "count": len(vehicles)})
		return
	}

	filename := fmt.Sprintf("fleet_%s.csv", time.Now().Format("20060102"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"ID", "Plate", "Type", "Brand", "Model", "Year", "Color",
		"CapacityKg", "CapacityM3", "MaxPallets",
		"GPSDeviceID", "GPSProvider",
		"InsuranceExpiry", "InsurancePolicy", "InsuranceCompany",
		"LastMaintenance", "NextMaintenanceDue", "MaintenanceIntervalKm",
		"CurrentMileage", "FuelType", "FuelConsumption",
		"Status", "CurrentDriverID", "CurrentZoneID",
		"PurchaseDate", "PurchasePrice", "VIN", "RegistrationExpiry",
		"CreatedAt", "UpdatedAt",
	}
	writer.Write(headers)

	for _, v := range vehicles {
		row := []string{
			fmt.Sprintf("%d", v.ID),
			v.Plate,
			string(v.Type),
			v.Brand,
			v.VehicleModel,
			fmt.Sprintf("%d", v.Year),
			v.Color,
			fmt.Sprintf("%.2f", v.CapacityKg),
			fmt.Sprintf("%.2f", v.CapacityM3),
			fmt.Sprintf("%d", v.MaxPallets),
			v.GPSDeviceID,
			v.GPSProvider,
			fmtTime(v.InsuranceExpiry),
			v.InsurancePolicy,
			v.InsuranceCompany,
			fmtTime(v.LastMaintenance),
			fmtTime(v.NextMaintenanceDue),
			fmt.Sprintf("%d", v.MaintenanceIntervalKm),
			fmt.Sprintf("%d", v.CurrentMileage),
			v.FuelType,
			fmt.Sprintf("%.2f", v.FuelConsumption),
			string(v.Status),
			fmt.Sprintf("%v", v.CurrentDriverID),
			fmt.Sprintf("%v", v.CurrentZoneID),
			fmtTime(v.PurchaseDate),
			fmt.Sprintf("%.2f", v.PurchasePrice),
			v.VIN,
			fmtTime(v.RegistrationExpiry),
			v.CreatedAt.Format(time.RFC3339),
			v.UpdatedAt.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

// LogisticExportProofs exports delivery proofs.
func LogisticExportProofs(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	format := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("format", "CSV")))
	if format != "CSV" && format != "JSON" {
		format = "CSV"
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

	// Get delivery calls in range first
	var callIDs []uint
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to).
		Pluck("id", &callIDs)

	if len(callIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{"message": "no deliveries in period", "data": []interface{}{}})
		return
	}

	var proofs []logistics.DeliveryProof
	q := database.DB.Model(&logistics.DeliveryProof{}).Where("delivery_call_id IN ?", callIDs)
	if proofType := strings.TrimSpace(c.Query("type")); proofType != "" {
		q = q.Where("type = ?", logistics.ProofType(proofType))
	}

	if err := q.Preload("DeliveryCall").Order("captured_at DESC").Find(&proofs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if format == "JSON" {
		c.JSON(http.StatusOK, gin.H{"data": proofs, "count": len(proofs)})
		return
	}

	filename := fmt.Sprintf("proofs_%s_to_%s.csv", from.Format("20060102"), to.Format("20060102"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	headers := []string{
		"ID", "DeliveryCallID", "DeliveryCode", "Type", "URL", "ThumbnailURL",
		"Latitude", "Longitude", "Accuracy",
		"CapturedAt", "CapturedBy", "Verified", "VerifiedAt",
		"OTPCode", "BarcodeValue", "BarcodeFormat", "SignerName",
		"Notes", "CreatedAt",
	}
	writer.Write(headers)

	for _, p := range proofs {
		deliveryCode := ""
		if p.DeliveryCall != nil {
			if dc, ok := (*p.DeliveryCall).(*delivery.DeliveryCall); ok {
				deliveryCode = dc.Code
			}
		}

		row := []string{
			fmt.Sprintf("%d", p.ID),
			fmt.Sprintf("%d", p.DeliveryCallID),
			deliveryCode,
			string(p.Type),
			p.URL,
			p.ThumbnailURL,
			fmt.Sprintf("%.6f", p.Latitude),
			fmt.Sprintf("%.6f", p.Longitude),
			fmt.Sprintf("%.2f", p.Accuracy),
			p.CapturedAt.Format(time.RFC3339),
			string(p.CapturedBy),
			fmt.Sprintf("%v", p.Verified),
			fmtTime(p.VerifiedAt),
			p.OTPCode,
			p.BarcodeValue,
			p.BarcodeFormat,
			p.SignerName,
			p.Notes,
			p.CreatedAt.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

func fmtTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
