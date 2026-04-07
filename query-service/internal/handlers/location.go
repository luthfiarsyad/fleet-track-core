package handlers

import (
	"net/http"
	"time"

	"github.com/fleet-track-bs/query-service/internal/db"
	"github.com/fleet-track-bs/query-service/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type LocationHandler struct {
	store *db.Store
}

func NewLocationHandler(store *db.Store) *LocationHandler {
	return &LocationHandler{store: store}
}

// LatestLocation handles GET /location/:id
func (h *LocationHandler) LatestLocation(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "vehicle id is required"})
		return
	}

	ctx := c.Request.Context()
	loc, err := h.store.GetLatestLocation(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "no location record found for this vehicle"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch latest location"})
		return
	}

	c.JSON(http.StatusOK, loc)
}

// History handles GET /history?start=...&end=...
func (h *LocationHandler) History(c *gin.Context) {
	startStr := c.Query("start")
	endStr := c.Query("end")

	if startStr == "" || endStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "start and end parameters are required"})
		return
	}

	start, err := time.Parse(time.RFC3339, startStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start timestamp format, use RFC3339"})
		return
	}

	end, err := time.Parse(time.RFC3339, endStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end timestamp format, use RFC3339"})
		return
	}

	ctx := c.Request.Context()
	locations, err := h.store.GetLocationHistory(ctx, start, end)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch location history"})
		return
	}

	if locations == nil {
		locations = []models.VehicleLocation{}
	}

	c.JSON(http.StatusOK, locations)
}
