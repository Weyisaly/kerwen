package database

import (
	"caravan/shared/pkg/models/users"
	"fmt"
	"log"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DefaultPermissions defines the canonical set of unique permission codes seeded into the database.
var DefaultPermissions = []users.Permission{
	// Super Admin Wildcard
	{Code: "*", Name: "Full System Access", Module: "system", Description: "Unrestricted access to all admin resources and actions", IsActive: true},

	// Admins & Permissions
	{Code: "admins.read", Name: "View Admins", Module: "admins", Description: "List and view administrator accounts", IsActive: true},
	{Code: "admins.create", Name: "Create Admins", Module: "admins", Description: "Create new administrator accounts", IsActive: true},
	{Code: "admins.update", Name: "Update Admins", Module: "admins", Description: "Modify administrator accounts and active status", IsActive: true},
	{Code: "admins.delete", Name: "Delete Admins", Module: "admins", Description: "Deactivate or delete administrator accounts", IsActive: true},

	{Code: "permissions.read", Name: "View Permissions", Module: "permissions", Description: "List available permission codes and role presets", IsActive: true},
	{Code: "permissions.write", Name: "Manage Permissions", Module: "permissions", Description: "Create, update, or deactivate permission definitions", IsActive: true},
	{Code: "permissions.assign", Name: "Assign Permissions", Module: "permissions", Description: "Grant or revoke permission codes for administrators", IsActive: true},

	// Finance
	{Code: "finance.read", Name: "View Finance", Module: "finance", Description: "View financial summaries, invoices, payouts, and credit agreements", IsActive: true},
	{Code: "finance.create", Name: "Create Finance Records", Module: "finance", Description: "Create financial records, payouts, and credit agreements", IsActive: true},
	{Code: "finance.update", Name: "Update Finance Records", Module: "finance", Description: "Update financial records, invoices, and credit terms", IsActive: true},
	{Code: "finance.delete", Name: "Delete Finance Records", Module: "finance", Description: "Remove or void financial records", IsActive: true},
	{Code: "finance.approve", Name: "Approve Financial Operations", Module: "finance", Description: "Approve payouts, refunds, and B2B credit limits", IsActive: true},
	{Code: "finance.export", Name: "Export Finance Reports", Module: "finance", Description: "Export financial statements and ledger reports", IsActive: true},

	// Users
	{Code: "users.read", Name: "View Users", Module: "users", Description: "View customers, businesses, employees, and delivery_agent agents", IsActive: true},
	{Code: "users.create", Name: "Create Users", Module: "users", Description: "Create user and business accounts", IsActive: true},
	{Code: "users.update", Name: "Update Users", Module: "users", Description: "Update user and business accounts", IsActive: true},
	{Code: "users.delete", Name: "Delete Users", Module: "users", Description: "Suspend or delete user accounts", IsActive: true},

	// Orders
	{Code: "orders.read", Name: "View Orders", Module: "orders", Description: "View orders, claims, and customer reports", IsActive: true},
	{Code: "orders.create", Name: "Create Orders", Module: "orders", Description: "Create manual orders", IsActive: true},
	{Code: "orders.update", Name: "Update Orders", Module: "orders", Description: "Update order statuses and resolve claims", IsActive: true},
	{Code: "orders.delete", Name: "Delete Orders", Module: "orders", Description: "Cancel or remove orders", IsActive: true},

	// Products
	{Code: "products.read", Name: "View Products", Module: "products", Description: "View catalog, categories, brands, and attributes", IsActive: true},
	{Code: "products.create", Name: "Create Products", Module: "products", Description: "Create products, categories, and brands", IsActive: true},
	{Code: "products.update", Name: "Update Products", Module: "products", Description: "Update catalog items", IsActive: true},
	{Code: "products.delete", Name: "Delete Products", Module: "products", Description: "Remove catalog items", IsActive: true},

	// Delivery
	{Code: "delivery_agent.read", Name: "View Delivery", Module: "delivery_agent", Description: "View delivery_agent zones, rates, calls, and fleet", IsActive: true},
	{Code: "delivery_agent.create", Name: "Create Delivery Config", Module: "delivery_agent", Description: "Create delivery_agent zones, rates, and surges", IsActive: true},
	{Code: "delivery_agent.update", Name: "Update Delivery Config", Module: "delivery_agent", Description: "Update delivery_agent settings and resolve SOS alerts", IsActive: true},
	{Code: "delivery_agent.delete", Name: "Delete Delivery Config", Module: "delivery_agent", Description: "Remove delivery_agent zones or rates", IsActive: true},

	// Subscriptions
	{Code: "subscriptions.read", Name: "View Subscriptions", Module: "subscriptions", Description: "View subscription plans, business subscriptions, and invoices", IsActive: true},
	{Code: "subscriptions.create", Name: "Create Subscriptions", Module: "subscriptions", Description: "Create subscription plans and assignments", IsActive: true},
	{Code: "subscriptions.update", Name: "Update Subscriptions", Module: "subscriptions", Description: "Update subscription plans and statuses", IsActive: true},
	{Code: "subscriptions.delete", Name: "Delete Subscriptions", Module: "subscriptions", Description: "Remove subscription plans", IsActive: true},

	// Advertisements
	{Code: "ads.read", Name: "View Advertisements", Module: "ads", Description: "View ad placements, campaigns, and interactions", IsActive: true},
	{Code: "ads.create", Name: "Create Advertisements", Module: "ads", Description: "Create ad placements and campaigns", IsActive: true},
	{Code: "ads.update", Name: "Update Advertisements", Module: "ads", Description: "Update ad campaigns", IsActive: true},
	{Code: "ads.delete", Name: "Delete Advertisements", Module: "ads", Description: "Remove ad campaigns", IsActive: true},

	// Feedback
	{Code: "feedback.read", Name: "View Feedback", Module: "feedback", Description: "View reviews and platform feedback", IsActive: true},
	{Code: "feedback.create", Name: "Create Feedback", Module: "feedback", Description: "Create feedback responses", IsActive: true},
	{Code: "feedback.update", Name: "Update Feedback", Module: "feedback", Description: "Moderate or approve reviews", IsActive: true},
	{Code: "feedback.delete", Name: "Delete Feedback", Module: "feedback", Description: "Remove reviews or feedback", IsActive: true},

	// Location
	{Code: "location.read", Name: "View Locations", Module: "location", Description: "View countries, cities, districts, and currencies", IsActive: true},
	{Code: "location.create", Name: "Create Locations", Module: "location", Description: "Create geographic entities and currencies", IsActive: true},
	{Code: "location.update", Name: "Update Locations", Module: "location", Description: "Update geographic entities and currency rates", IsActive: true},
	{Code: "location.delete", Name: "Delete Locations", Module: "location", Description: "Remove geographic entities", IsActive: true},

	// Notifications
	{Code: "notifications.read", Name: "View Notifications", Module: "notifications", Description: "View notifications and templates", IsActive: true},
	{Code: "notifications.create", Name: "Send Notifications", Module: "notifications", Description: "Send broadcasts and create templates", IsActive: true},
	{Code: "notifications.update", Name: "Update Notifications", Module: "notifications", Description: "Update notification templates and preferences", IsActive: true},
	{Code: "notifications.delete", Name: "Delete Notifications", Module: "notifications", Description: "Delete notifications or templates", IsActive: true},

	// System
	{Code: "system.read", Name: "View System Settings", Module: "system", Description: "View system settings, feature flags, and activity logs", IsActive: true},
	{Code: "system.create", Name: "Create System Settings", Module: "system", Description: "Create system policies and feature flags", IsActive: true},
	{Code: "system.update", Name: "Update System Settings", Module: "system", Description: "Update platform settings and freezes", IsActive: true},
	{Code: "system.delete", Name: "Delete System Settings", Module: "system", Description: "Remove system policies or flags", IsActive: true},
}

// RolePermissionPresets maps standard admin access roles to their default permission codes.
var RolePermissionPresets = map[string][]string{
	users.AdminRoleSuperAdmin: {
		"*",
	},
	users.AdminRoleFinanceManager: {
		"finance.read",
		"finance.create",
		"finance.update",
		"finance.delete",
		"finance.approve",
		"finance.export",
	},
	users.AdminRoleOrderManager: {
		"orders.read",
		"orders.create",
		"orders.update",
		"orders.delete",
	},
	users.AdminRoleCatalogManager: {
		"products.read",
		"products.create",
		"products.update",
		"products.delete",
	},
	users.AdminRoleDeliveryManager: {
		"delivery_agent.read",
		"delivery_agent.create",
		"delivery_agent.update",
		"delivery_agent.delete",
	},
	users.AdminRoleMarketingManager: {
		"ads.read",
		"ads.create",
		"ads.update",
		"ads.delete",
		"notifications.read",
		"notifications.create",
	},
	users.AdminRoleSupportManager: {
		"feedback.read",
		"feedback.update",
		"users.read",
		"orders.read",
	},
	users.AdminRoleUserManager: {
		"users.read",
		"users.create",
		"users.update",
		"users.delete",
	},
	users.AdminRoleSystemAdmin: {
		"system.read",
		"system.create",
		"system.update",
		"system.delete",
		"location.read",
		"location.create",
		"location.update",
		"location.delete",
	},
}

// SeedPermissions idempotently upserts all canonical permission codes into the database.
func SeedPermissions(db *gorm.DB) error {
	for _, perm := range DefaultPermissions {
		err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "module", "description"}),
		}).Create(&perm).Error
		if err != nil {
			return fmt.Errorf("seed permission %q: %w", perm.Code, err)
		}
	}
	log.Printf("seeded %d permissions", len(DefaultPermissions))
	return nil
}

// AssignPermissionsByCode replaces an admin's assigned permissions using unique permission codes.
func AssignPermissionsByCode(db *gorm.DB, adminID uint, codes []string, grantedBy uint) error {
	cleanCodes := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" {
			continue
		}
		if _, ok := seen[code]; !ok {
			seen[code] = struct{}{}
			cleanCodes = append(cleanCodes, code)
		}
	}

	var perms []users.Permission
	if len(cleanCodes) > 0 {
		if err := db.Where("code IN ? AND is_active = ?", cleanCodes, true).Find(&perms).Error; err != nil {
			return fmt.Errorf("lookup permissions: %w", err)
		}
		if len(perms) != len(cleanCodes) {
			found := make(map[string]bool, len(perms))
			for _, p := range perms {
				found[p.Code] = true
			}
			var missing []string
			for _, c := range cleanCodes {
				if !found[c] {
					missing = append(missing, c)
				}
			}
			return fmt.Errorf("unknown or inactive permission codes: %s", strings.Join(missing, ", "))
		}
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("admin_id = ?", adminID).Delete(&users.AdminPermission{}).Error; err != nil {
			return err
		}
		if len(perms) > 0 {
			links := make([]users.AdminPermission, 0, len(perms))
			for _, p := range perms {
				links = append(links, users.AdminPermission{
					AdminID:      adminID,
					PermissionID: p.ID,
					GrantedBy:    grantedBy,
				})
			}
			if err := tx.Create(&links).Error; err != nil {
				return err
			}
		}
		return tx.Model(&users.Admin{}).
			Where("id = ?", adminID).
			Update("permissions", datatypes.NewJSONType(cleanCodes)).Error
	})
}

// SeedDefaultSuperAdmin creates an initial super_admin account if no admin records exist yet.
func SeedDefaultSuperAdmin(db *gorm.DB) error {
	var count int64
	if err := db.Model(&users.Admin{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	login := strings.TrimSpace(os.Getenv("SEED_ADMIN_LOGIN"))
	if login == "" {
		login = "superadmin"
	}
	email := strings.TrimSpace(os.Getenv("SEED_ADMIN_EMAIL"))
	if email == "" {
		email = "superadmin@caravan.local"
	}
	password := os.Getenv("SEED_ADMIN_PASSWORD")
	usingDefaultPassword := false
	if password == "" {
		password = "SuperAdmin123!"
		usingDefaultPassword = true
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}

	admin := users.Admin{
		Login:       login,
		Email:       email,
		Password:    string(hash),
		UserRole:    "admin",
		AccessRole:  users.AdminRoleSuperAdmin,
		Name:        "Super",
		Lastname:    "Admin",
		Permissions: datatypes.NewJSONType([]string{"*"}),
		IsActive:    true,
	}
	if err := db.Create(&admin).Error; err != nil {
		return err
	}
	if err := AssignPermissionsByCode(db, admin.ID, []string{"*"}, admin.ID); err != nil {
		return err
	}

	if usingDefaultPassword {
		log.Printf("WARNING: seeded default super_admin (login=%s email=%s) with default password; change it immediately", login, email)
	} else {
		log.Printf("seeded initial super_admin (login=%s email=%s)", login, email)
	}
	return nil
}
