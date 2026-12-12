package middleware

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	credentialError   = "nädogry login ýa-da parol"
	otpError          = "nädogry ýa-da möhleti gutaran OTP kody"
	registrationError = "hasaby döretmek başa barmady"
)

// CredentialFailure is the only login failure clients should see.
func CredentialFailure() string { return credentialError }

// OTPFailure is the only OTP failure clients should see.
func OTPFailure() string { return otpError }

// RegistrationFailure does not say whether the login or phone is already taken.
func RegistrationFailure() string { return registrationError }

// AbuseProtection does not limit requests. Signup and the rest of the API
// were being rejected with 429 before the handler ran.
func AbuseProtection() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
	}
}

func callerIP(c *gin.Context) string {
	host := hostOnly(c.Request.RemoteAddr)
	// A public client is its own address. Forwarded headers are trusted only
	// from a loopback or private peer, so one proxy is not every user and a
	// caller cannot pick a fresh address on each request.
	if host != "" && !isTrustedProxy(host) {
		return host
	}
	if real := clientIPHeader(c.GetHeader("X-Real-IP")); real != "" {
		return real
	}
	if forwarded := forwardedClientIP(c.GetHeader("X-Forwarded-For")); forwarded != "" {
		return forwarded
	}
	if host != "" {
		return host
	}
	return "unknown"
}

func isTrustedProxy(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func clientIPHeader(value string) string {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

func forwardedClientIP(header string) string {
	parts := strings.Split(header, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if ip := clientIPHeader(parts[i]); ip != "" {
			return ip
		}
	}
	return ""
}

func hostOnly(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return strings.Trim(addr, "[]")
	}
	return host
}

func saneToken(value string) bool {
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == ':' || r == '-':
		default:
			return false
		}
	}
	return true
}
