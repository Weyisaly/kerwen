package database

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	defaultMaxOpenConns     = 20
	defaultMaxIdleConns     = 5
	defaultConnMaxLifetime  = 30 * time.Minute
	defaultConnMaxIdleTime  = 5 * time.Minute
	defaultConnectTimeout   = 5 * time.Second
	defaultStatementTimeout = 15 * time.Second
	defaultLockTimeout      = 5 * time.Second
)

// Config is the protected database configuration. The password is never logged.
type Config struct {
	Host             string
	Port             string
	User             string
	Password         string
	Name             string
	SSLMode          string
	SSLRootCert      string
	MaxOpenConns     int
	MaxIdleConns     int
	ConnMaxLifetime  time.Duration
	ConnMaxIdleTime  time.Duration
	ConnectTimeout   time.Duration
	StatementTimeout time.Duration
	LockTimeout      time.Duration
}

// ConfigFromEnv reads the database settings from the process environment.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Host:             envDefault("DB_HOST", "127.0.0.1"),
		Port:             envDefault("DB_PORT", "5432"),
		User:             os.Getenv("DB_USER"),
		Password:         os.Getenv("DB_PASSWORD"),
		Name:             os.Getenv("DB_NAME"),
		SSLMode:          envDefault("DB_SSLMODE", "disable"),
		SSLRootCert:      os.Getenv("DB_SSLROOTCERT"),
		MaxOpenConns:     envInt("DB_MAX_OPEN_CONNS", defaultMaxOpenConns),
		MaxIdleConns:     envInt("DB_MAX_IDLE_CONNS", defaultMaxIdleConns),
		ConnMaxLifetime:  envDuration("DB_CONN_MAX_LIFETIME", defaultConnMaxLifetime),
		ConnMaxIdleTime:  envDuration("DB_CONN_MAX_IDLE_TIME", defaultConnMaxIdleTime),
		ConnectTimeout:   envDuration("DB_CONNECT_TIMEOUT", defaultConnectTimeout),
		StatementTimeout: envDuration("DB_STATEMENT_TIMEOUT", defaultStatementTimeout),
		LockTimeout:      envDuration("DB_LOCK_TIMEOUT", defaultLockTimeout),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks credentials, pool bounds, and TLS policy.
// Loopback may use an unencrypted connection. Every other host must use
// verify-full or verify-ca so the server certificate is checked.
func (c Config) Validate() error {
	if strings.TrimSpace(c.User) == "" || c.Password == "" || strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("DB_USER, DB_PASSWORD, and DB_NAME are required")
	}
	if _, err := strconv.Atoi(c.Port); err != nil || c.Port == "" {
		return fmt.Errorf("DB_PORT is invalid")
	}
	if c.MaxOpenConns < 1 || c.MaxIdleConns < 0 || c.MaxIdleConns > c.MaxOpenConns {
		return fmt.Errorf("connection pool limits are invalid")
	}
	if c.ConnMaxLifetime <= 0 || c.ConnMaxIdleTime <= 0 || c.ConnectTimeout <= 0 || c.StatementTimeout <= 0 || c.LockTimeout <= 0 {
		return fmt.Errorf("connection timeouts must be positive")
	}
	mode := strings.ToLower(strings.TrimSpace(c.SSLMode))
	if mode == "allow" || mode == "prefer" || mode == "require" {
		return fmt.Errorf("DB_SSLMODE %s does not validate the server certificate", mode)
	}
	if !isLoopback(c.Host) {
		if mode != "verify-full" && mode != "verify-ca" {
			return fmt.Errorf("remote PostgreSQL requires certificate validation")
		}
		if strings.TrimSpace(c.SSLRootCert) == "" {
			return fmt.Errorf("DB_SSLROOTCERT is required for remote PostgreSQL")
		}
	}
	if mode == "verify-full" || mode == "verify-ca" {
		if strings.TrimSpace(c.SSLRootCert) == "" {
			return fmt.Errorf("DB_SSLROOTCERT is required when DB_SSLMODE is %s", mode)
		}
	}
	if mode != "disable" && mode != "verify-full" && mode != "verify-ca" {
		return fmt.Errorf("DB_SSLMODE is not supported")
	}
	return nil
}

func (c Config) dsn() string {
	parts := []string{
		"host=" + c.Host,
		"port=" + c.Port,
		"user=" + c.User,
		"password=" + c.Password,
		"dbname=" + c.Name,
		"sslmode=" + c.SSLMode,
		"connect_timeout=" + strconv.Itoa(connectSeconds(c.ConnectTimeout)),
		"statement_timeout=" + strconv.Itoa(int(c.StatementTimeout.Milliseconds())),
		"lock_timeout=" + strconv.Itoa(int(c.LockTimeout.Milliseconds())),
		"TimeZone=UTC",
	}
	if c.SSLRootCert != "" {
		parts = append(parts, "sslrootcert="+c.SSLRootCert)
	}
	return strings.Join(parts, " ")
}

// Open dials PostgreSQL, applies the pool, and checks the connection before returning.
func Open(ctx context.Context, cfg Config) (*gorm.DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	db, err := gorm.Open(postgres.Open(cfg.dsn()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

// Ping checks the live pool with the caller's deadline.
func Ping(ctx context.Context) error {
	if DB == nil {
		return fmt.Errorf("database is not connected")
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func connectSeconds(timeout time.Duration) int {
	seconds := int(timeout / time.Second)
	if seconds < 1 {
		return 1
	}
	return seconds
}

func isLoopback(host string) bool {
	host = strings.TrimSpace(host)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func envDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}
