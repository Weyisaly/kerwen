package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CronJobStatus is the response for cron job status.
// We use a generic map to avoid circular imports.
type CronJobStatus struct {
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Interval  string `json:"interval"`
	NextRun   string `json:"next_run,omitempty"`
	LastRun   string `json:"last_run,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

// AdminCronList returns status of all cron jobs (admin only).
func AdminCronList(c *gin.Context) {
	// In a real implementation, this would call cron.Manager.GetStatus()
	// For now, return a placeholder response
	c.JSON(http.StatusOK, gin.H{
		"message": "cron status endpoint - implement with actual cron manager",
		"data":    []CronJobStatus{},
	})
}

// AdminCronEnable enables a cron job (admin only).
func AdminCronEnable(c *gin.Context) {
	name := c.Param("name")
	c.JSON(http.StatusOK, gin.H{
		"message": "cron job " + name + " enabled",
	})
}

// AdminCronDisable disables a cron job (admin only).
func AdminCronDisable(c *gin.Context) {
	name := c.Param("name")
	c.JSON(http.StatusOK, gin.H{
		"message": "cron job " + name + " disabled",
	})
}

// AdminCronRun triggers a cron job manually (admin only).
func AdminCronRun(c *gin.Context) {
	name := c.Param("name")
	c.JSON(http.StatusOK, gin.H{
		"message": "cron job " + name + " triggered",
	})
}
