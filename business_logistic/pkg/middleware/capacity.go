package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxInFlight       = 256
	maxInFlightPerIP  = 32
	maxWebSocketConns = 100
)

// Capacity rejects work the process cannot run. It is the application
// backstop for request floods that have already reached this host.
func Capacity() gin.HandlerFunc {
	return newCapacity(maxInFlight, maxInFlightPerIP, maxWebSocketConns)
}

func newCapacity(total, perIP, sockets int) gin.HandlerFunc {
	gate := &capacityGate{perIP: map[string]int{}}
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/health" {
			c.Next()
			return
		}
		ip := callerIP(c)
		socket := isSocket(c)
		if !gate.enter(ip, socket, total, perIP, sockets) {
			c.Header("Retry-After", "2")
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "busy"})
			return
		}
		defer gate.leave(ip, socket)
		c.Next()
	}
}

func isSocket(c *gin.Context) bool {
	if strings.Contains(strings.ToLower(c.GetHeader("Upgrade")), "websocket") {
		return true
	}
	path := c.Request.URL.Path
	return path == "/ws" || strings.HasSuffix(path, "/ws") || strings.Contains(path, "/ws/")
}

type capacityGate struct {
	mu      sync.Mutex
	total   int
	sockets int
	perIP   map[string]int
}

func (g *capacityGate) enter(ip string, socket bool, total, perIP, sockets int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if socket {
		if g.sockets >= sockets || g.perIP[ip] >= perIP {
			return false
		}
		g.sockets++
		g.perIP[ip]++
		return true
	}
	if g.total >= total || g.perIP[ip] >= perIP {
		return false
	}
	g.total++
	g.perIP[ip]++
	return true
}

func (g *capacityGate) leave(ip string, socket bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if socket {
		if g.sockets > 0 {
			g.sockets--
		}
	} else if g.total > 0 {
		g.total--
	}
	if g.perIP[ip] > 1 {
		g.perIP[ip]--
		return
	}
	delete(g.perIP, ip)
}

// RequestDeadline bounds ordinary API work. Uploads and websockets keep
// the longer server timeouts because they are long-lived by design.
func RequestDeadline() gin.HandlerFunc {
	return func(c *gin.Context) {
		if isSocket(c) {
			c.Next()
			return
		}
		limit := 30 * time.Second
		if strings.HasPrefix(c.ContentType(), "multipart/") {
			limit = 2 * time.Minute
		}
		ctx, cancel := withDeadline(c, limit)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
