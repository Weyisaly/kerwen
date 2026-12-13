package handlers

import (
	"caravan/internal/cron"
	"errors"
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
	manager := cron.DefaultManager
	if manager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "cron manager is unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": manager.GetStatus()})
}

// AdminCronEnable enables a cron job (admin only).
func AdminCronEnable(c *gin.Context) {
	setCronEnabled(c, true)
}

// AdminCronDisable disables a cron job (admin only).
func AdminCronDisable(c *gin.Context) {
	setCronEnabled(c, false)
}

// AdminCronRun triggers a cron job manually (admin only).
func AdminCronRun(c *gin.Context) {
	name := c.Param("name")
	if cron.DefaultManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "cron manager is unavailable"})
		return
	}
	if err := cron.DefaultManager.RunNow(name); err != nil {
		if errors.Is(err, cron.ErrJobNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cron job not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cron job failed", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "cron job completed", "name": name})
}

func setCronEnabled(c *gin.Context, enabled bool) {
	if cron.DefaultManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "cron manager is unavailable"})
		return
	}
	name := c.Param("name")
	if err := cron.DefaultManager.SetEnabled(name, enabled); err != nil {
		if errors.Is(err, cron.ErrJobNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cron job not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to update cron job"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "cron job state updated", "name": name, "enabled": enabled})
}
