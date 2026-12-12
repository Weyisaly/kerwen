package logistics

import (
	"time"

	"gorm.io/gorm"
)

// VehicleStatus defines the lifecycle status of a logistics vehicle.
type VehicleStatus string

const (
	VehicleStatusActive      VehicleStatus = "ACTIVE"
	VehicleStatusMaintenance VehicleStatus = "MAINTENANCE"
	VehicleStatusRetired     VehicleStatus = "RETIRED"
	VehicleStatusInactive    VehicleStatus = "INACTIVE"
)

// VehicleType defines the type of logistics vehicle.
type VehicleType string

const (
	VehicleTypeVan            VehicleType = "VAN"
	VehicleTypeTruck          VehicleType = "TRUCK"
	VehicleTypeMotorcycle     VehicleType = "MOTORCYCLE"
	VehicleTypeBicycle        VehicleType = "BICYCLE"
	VehicleTypeElectricVan    VehicleType = "ELECTRIC_VAN"
	VehicleTypeCargoBike      VehicleType = "CARGO_BIKE"
	VehicleTypePickup         VehicleType = "PICKUP"
)

// LogisticsVehicle represents a vehicle in the logistics fleet.
type LogisticsVehicle struct {
	gorm.Model

	BusinessID     uint          `json:"business_id" form:"business_id" gorm:"index;not null"`
	Plate          string        `json:"plate" form:"plate" gorm:"size:20;uniqueIndex;not null"` // Госномер
	Type           VehicleType   `json:"type" form:"type" gorm:"size:32;not null;index"`
	Brand        string `json:"brand,omitempty" form:"brand" gorm:"size:64"`
	VehicleModel string `json:"model,omitempty" form:"model" gorm:"size:64"`
	Year         int    `json:"year,omitempty" form:"year"`
	Color        string `json:"color,omitempty" form:"color" gorm:"size:32"`

	CapacityKg   float64 `json:"capacity_kg" form:"capacity_kg" gorm:"type:decimal(10,2);default:0"`   // Грузоподъёмность кг
	CapacityM3     float64       `json:"capacity_m3" form:"capacity_m3" gorm:"type:decimal(10,2);default:0"`   // Объём м³
	MaxPallets     int           `json:"max_pallets,omitempty" form:"max_pallets" gorm:"default:0"`              // Макс паллет

	GPSDeviceID    string        `json:"gps_device_id,omitempty" form:"gps_device_id" gorm:"size:64;uniqueIndex"`
	GPSProvider    string        `json:"gps_provider,omitempty" form:"gps_provider" gorm:"size:64"`

	InsuranceExpiry     *time.Time `json:"insurance_expiry,omitempty" form:"insurance_expiry" gorm:"index"`
	InsurancePolicy     string     `json:"insurance_policy,omitempty" form:"insurance_policy" gorm:"size:128"`
	InsuranceCompany    string     `json:"insurance_company,omitempty" form:"insurance_company" gorm:"size:128"`

	LastMaintenance     *time.Time `json:"last_maintenance,omitempty" form:"last_maintenance"`
	NextMaintenanceDue  *time.Time `json:"next_maintenance_due,omitempty" form:"next_maintenance_due" gorm:"index"`
	MaintenanceIntervalKm int       `json:"maintenance_interval_km,omitempty" form:"maintenance_interval_km" gorm:"default:10000"`

	CurrentMileage      int        `json:"current_mileage" form:"current_mileage" gorm:"default:0"`
	FuelType            string     `json:"fuel_type,omitempty" form:"fuel_type" gorm:"size:32"` // DIESEL, PETROL, ELECTRIC, HYBRID, CNG
	FuelConsumption     float64    `json:"fuel_consumption,omitempty" form:"fuel_consumption" gorm:"type:decimal(5,2)"` // л/100км

	Status            VehicleStatus `json:"status" form:"status" gorm:"size:24;default:'ACTIVE';index"`
	CurrentDriverID   *uint         `json:"current_driver_id,omitempty" form:"current_driver_id" gorm:"index"`
	CurrentZoneID     *uint         `json:"current_zone_id,omitempty" form:"current_zone_id" gorm:"index"`

	PurchaseDate      *time.Time   `json:"purchase_date,omitempty" form:"purchase_date"`
	PurchasePrice     float64      `json:"purchase_price,omitempty" form:"purchase_price" gorm:"type:decimal(14,2)"`
	VIN               string       `json:"vin,omitempty" form:"vin" gorm:"size:32;uniqueIndex"`
	RegistrationExpiry *time.Time  `json:"registration_expiry,omitempty" form:"registration_expiry" gorm:"index"`

	Notes             string       `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	Business      *interface{} `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
	CurrentDriver *interface{} `json:"-" gorm:"foreignKey:CurrentDriverID;references:ID"`
	CurrentZone   *interface{} `json:"-" gorm:"foreignKey:CurrentZoneID;references:ID"`
}

// TableName returns the table name for the LogisticsVehicle model.
func (LogisticsVehicle) TableName() string {
	return "logistics_vehicles"
}

// IsAvailable checks if vehicle is available for assignment.
func (v *LogisticsVehicle) IsAvailable() bool {
	return v.Status == VehicleStatusActive &&
		(v.InsuranceExpiry == nil || v.InsuranceExpiry.After(time.Now())) &&
		(v.RegistrationExpiry == nil || v.RegistrationExpiry.After(time.Now()))
}

// NeedsMaintenance checks if vehicle needs maintenance.
func (v *LogisticsVehicle) NeedsMaintenance() bool {
	if v.NextMaintenanceDue != nil && v.NextMaintenanceDue.Before(time.Now()) {
		return true
	}
	if v.MaintenanceIntervalKm > 0 && v.CurrentMileage > 0 {
		// Approximate: if no last maintenance recorded, check mileage
		if v.LastMaintenance == nil || v.LastMaintenance.IsZero() {
			return v.CurrentMileage >= v.MaintenanceIntervalKm
		}
	}
	return false
}

// DaysUntilInsuranceExpiry returns days until insurance expires.
func (v *LogisticsVehicle) DaysUntilInsuranceExpiry() int {
	if v.InsuranceExpiry == nil || v.InsuranceExpiry.IsZero() {
		return -1
	}
	diff := v.InsuranceExpiry.Sub(time.Now())
	if diff < 0 {
		return 0
	}
	return int(diff.Hours() / 24)
}

// DaysUntilRegistrationExpiry returns days until registration expires.
func (v *LogisticsVehicle) DaysUntilRegistrationExpiry() int {
	if v.RegistrationExpiry == nil || v.RegistrationExpiry.IsZero() {
		return -1
	}
	diff := v.RegistrationExpiry.Sub(time.Now())
	if diff < 0 {
		return 0
	}
	return int(diff.Hours() / 24)
}