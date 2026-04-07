// Package handler implements the Fiber v3 HTTP transport layer.
// Package name is 'handler' (not 'http') to avoid shadowing net/http.
package handler

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
	"github.com/luthfiarsyad/fleet-track-core/internal/service"
)

// Handler provides Fiber v3 route handlers for location queries.
// In Fiber v3, the handler signature is func(fiber.Ctx) error
// where fiber.Ctx is an interface (not *fiber.Ctx as in v2).
type Handler struct {
	svc service.LocationService
	log *slog.Logger
}

// NewHandler constructs a Handler via dependency injection.
func NewHandler(svc service.LocationService, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// RegisterRoutes attaches all routes to the Fiber app.
func (h *Handler) RegisterRoutes(app *fiber.App) {
	app.Get("/health", h.health)
	app.Get("/location/:id", h.getLatest)
	app.Get("/history", h.getHistory)
}

// health handles GET /health
func (h *Handler) health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

// getLatest handles GET /location/:id
// Single index-only scan via the (vehicle_id, created_at DESC) composite index.
func (h *Handler) getLatest(c fiber.Ctx) error {
	vehicleID := c.Params("id")
	if vehicleID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "vehicle id is required")
	}

	loc, err := h.svc.GetLatest(c.Context(), vehicleID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "no location found for this vehicle")
		}
		h.log.Error("getLatest failed", "vehicle_id", vehicleID, "err", err)
		return fiber.NewError(fiber.StatusInternalServerError, "internal error")
	}

	return c.JSON(loc)
}

// getHistory handles GET /history?vehicle_id=<optional>&start=<RFC3339>&end=<RFC3339>
// vehicle_id is optional — omit to query across all vehicles.
// Results are capped at 500 rows server-side.
func (h *Handler) getHistory(c fiber.Ctx) error {
	vehicleID := c.Query("vehicle_id") // optional

	startStr := c.Query("start")
	endStr := c.Query("end")
	if startStr == "" || endStr == "" {
		return fiber.NewError(fiber.StatusBadRequest, "query params 'start' and 'end' are required (RFC3339 format)")
	}

	start, err := time.Parse(time.RFC3339, startStr)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid 'start' timestamp: must be RFC3339")
	}

	end, err := time.Parse(time.RFC3339, endStr)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid 'end' timestamp: must be RFC3339")
	}

	if end.Before(start) {
		return fiber.NewError(fiber.StatusBadRequest, "'end' must be after 'start'")
	}

	locs, err := h.svc.GetHistory(c.Context(), vehicleID, start, end)
	if err != nil {
		h.log.Error("getHistory failed", "err", err)
		return fiber.NewError(fiber.StatusInternalServerError, "internal error")
	}

	// Guarantee [] over null for an empty result set.
	if locs == nil {
		locs = []domain.VehicleLocation{}
	}

	return c.JSON(locs)
}

// ErrorHandler is a centralized Fiber v3 error handler.
// Register it via fiber.Config{ErrorHandler: handler.ErrorHandler}.
// Note: Fiber v3 ErrorHandler signature uses fiber.Ctx (interface), not *fiber.Ctx.
func ErrorHandler(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "internal server error"

	var fe *fiber.Error
	if errors.As(err, &fe) {
		code = fe.Code
		msg = fe.Message
	}

	return c.Status(code).JSON(fiber.Map{"error": msg})
}
