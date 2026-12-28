package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"turgunov-queue/internal/models"
	"turgunov-queue/internal/service"
	"turgunov-queue/internal/ws"
)

type Handler struct {
	Service   *service.QueueService
	Hub       *ws.Hub
	Publisher ws.Publisher
}

func (h *Handler) RegisterRoutes(r *gin.Engine, auth gin.HandlerFunc, requireMaster gin.HandlerFunc, requireAdmin gin.HandlerFunc) {
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	r.GET("/branches", func(c *gin.Context) {
		rows, err := h.Service.Branches(c.Request.Context())
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to load branches"})
			return
		}
		c.JSON(200, rows)
	})
	r.GET("/branches/:id/masters", h.getBranchMasters)
	r.POST("/queue/join", h.joinQueue)
	r.GET("/queue/status/:id", h.getQueueStatus)
	r.GET("/ws/branch/:id", h.wsBranch)

	master := r.Group("/", auth, requireMaster)
	master.GET("/master/queue", h.getMasterQueue)
	master.POST("/queue/:id/call", h.callClient)
	master.POST("/queue/:id/start", h.startService)
	master.POST("/queue/:id/reject", h.rejectClient)
	master.POST("/queue/:id/complete", h.completeService)

	admin := r.Group("/admin", auth, requireAdmin)
	admin.GET("/stats/retention", h.retentionStats)
	admin.GET("/stats/daily", h.dailyStats)
}

func (h *Handler) wsBranch(c *gin.Context) {
	branchID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || branchID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid branch id"})
		return
	}
	h.Hub.ServeWS(c.Writer, c.Request, branchID)
}

func (h *Handler) getBranchMasters(c *gin.Context) {
	branchID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || branchID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid branch id"})
		return
	}
	masters, err := h.Service.GetBranchMasters(c.Request.Context(), branchID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load masters"})
		return
	}
	c.JSON(http.StatusOK, masters)
}

func (h *Handler) joinQueue(c *gin.Context) {
	var req struct {
		BranchID           int64  `json:"branch_id"`
		MasterID           int64  `json:"master_id"`
		ClientName         string `json:"client_name"`
		ClientPhone        string `json:"client_phone"`
		ServiceDurationMin int    `json:"service_duration_min"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.Service.JoinQueue(c.Request.Context(), service.JoinQueueRequest{
		BranchID:           req.BranchID,
		MasterID:           req.MasterID,
		ClientName:         req.ClientName,
		ClientPhone:        req.ClientPhone,
		ServiceDurationMin: req.ServiceDurationMin,
	})
	if err != nil {
		status := http.StatusInternalServerError
		switch err {
		case service.ErrValidation:
			status = http.StatusBadRequest
		case service.ErrNotFound:
			status = http.StatusNotFound
		case service.ErrInvalidState:
			status = http.StatusConflict
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	_ = h.emitQueueUpdated(c.Request.Context(), resp.Entry.BranchID)
	c.JSON(http.StatusCreated, gin.H{"queue_entry": resp.Entry, "estimated_wait_time_min": resp.EstimatedWaitTimeMin})
}

func (h *Handler) getQueueStatus(c *gin.Context) {
	entryID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || entryID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entry id"})
		return
	}
	entry, err := h.Service.GetQueueStatus(c.Request.Context(), entryID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == service.ErrNotFound {
			status = http.StatusNotFound
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": entry.ID, "branch_id": entry.BranchID, "master_id": entry.MasterID, "status": entry.Status, "position": entry.Position, "estimated_wait_time_min": entry.EstimatedWaitTimeMin, "service_duration_min": entry.ServiceDurationMin, "called_at": entry.CalledAt})
}

func (h *Handler) getMasterQueue(c *gin.Context) {
	masterID := getMasterID(c)
	entries, err := h.Service.GetMasterQueue(c.Request.Context(), masterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load queue"})
		return
	}
	c.JSON(http.StatusOK, entries)
}

func (h *Handler) callClient(c *gin.Context) {
	entryID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || entryID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entry id"})
		return
	}
	masterID := getMasterID(c)
	entry, err := h.Service.CallClient(c.Request.Context(), masterID, entryID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == service.ErrInvalidState {
			status = http.StatusConflict
		} else if err == service.ErrNotFound {
			status = http.StatusNotFound
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	master, err := h.Service.GetMaster(c.Request.Context(), masterID)
	if err == nil {
		_ = h.emitClientCalled(c.Request.Context(), entry.BranchID, entry, master)
	}
	_ = h.emitQueueUpdated(c.Request.Context(), entry.BranchID)
	c.JSON(http.StatusOK, entry)
}

func (h *Handler) startService(c *gin.Context) {
	entryID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || entryID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entry id"})
		return
	}
	masterID := getMasterID(c)
	branchID, err := h.Service.StartService(c.Request.Context(), masterID, entryID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == service.ErrInvalidState {
			status = http.StatusConflict
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	_ = h.emitQueueUpdated(c.Request.Context(), branchID)
	c.JSON(http.StatusOK, gin.H{"status": "started"})
}

func (h *Handler) rejectClient(c *gin.Context) {
	entryID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || entryID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entry id"})
		return
	}
	masterID := getMasterID(c)
	action, branchID, err := h.Service.RejectClient(c.Request.Context(), masterID, entryID)
	if err != nil {
		status := http.StatusInternalServerError
		if err == service.ErrInvalidState {
			status = http.StatusConflict
		} else if err == service.ErrNotFound {
			status = http.StatusNotFound
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	_ = h.emitQueueUpdated(c.Request.Context(), branchID)
	c.JSON(http.StatusOK, gin.H{"result": action})
}

func (h *Handler) completeService(c *gin.Context) {
	entryID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || entryID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid entry id"})
		return
	}
	var req struct {
		Amount float64 `json:"amount"`
		Method string  `json:"method"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	masterID := getMasterID(c)
	branchID, err := h.Service.CompleteService(c.Request.Context(), masterID, entryID, req.Amount, req.Method)
	if err != nil {
		status := http.StatusInternalServerError
		if err == service.ErrInvalidState || err == service.ErrValidation {
			status = http.StatusConflict
		}
		if status == 500 {
			c.JSON(500, gin.H{"error": "Queue operation failed"})
			return
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	_ = h.emitQueueUpdated(c.Request.Context(), branchID)
	c.JSON(http.StatusOK, gin.H{"status": "completed"})
}

func (h *Handler) retentionStats(c *gin.Context) {
	stats, err := h.Service.GetRetentionStats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute stats"})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (h *Handler) dailyStats(c *gin.Context) {
	dateStr := c.Query("date")
	var date time.Time
	var err error
	if dateStr == "" {
		date = time.Now().UTC()
	} else {
		date, err = time.Parse("2006-01-02", dateStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date"})
			return
		}
	}
	rows, err := h.Service.GetDailyStats(c.Request.Context(), date)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute stats"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

func (h *Handler) emitQueueUpdated(ctx context.Context, branchID int64) error {
	queue, err := h.Service.GetBranchQueue(ctx, branchID)
	if err != nil {
		return err
	}
	event := ws.Event{
		Type:     "queue_updated",
		BranchID: branchID,
		Payload:  gin.H{"queue": queue},
	}
	if h.Hub != nil {
		h.Hub.Broadcast(event)
	}
	if h.Publisher != nil {
		_ = h.Publisher.Publish(ctx, event)
	}
	return nil
}

func (h *Handler) emitClientCalled(ctx context.Context, branchID int64, entry models.QueueEntryWithClient, master models.Master) error {
	event := ws.Event{
		Type:     "client_called",
		BranchID: branchID,
		Payload: gin.H{
			"queue_entry_id": entry.ID,

			"master_name": master.Name,
			"position":    entry.Position,
		},
	}
	if h.Hub != nil {
		h.Hub.Broadcast(event)
	}
	if h.Publisher != nil {
		_ = h.Publisher.Publish(ctx, event)
	}
	return nil
}

func getMasterID(c *gin.Context) int64 {
	val, ok := c.Get("master_id")
	if !ok {
		return 0
	}
	id, _ := val.(int64)
	return id
}
