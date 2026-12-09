package v1

import (
	"net/http"
	"strconv"
	"strings"

	"nairo/api_service/internal/api/middleware"
	"nairo/api_service/internal/service"

	"github.com/gin-gonic/gin"
)

type ConsoleDeviceNotifyHandler struct {
	svc *service.DeviceNotifyService
}

func NewConsoleDeviceNotifyHandler(svc *service.DeviceNotifyService) *ConsoleDeviceNotifyHandler {
	return &ConsoleDeviceNotifyHandler{svc: svc}
}

func (h *ConsoleDeviceNotifyHandler) List(c *gin.Context) {
	uid, _ := c.Get(middleware.CtxConsoleUserID)
	userID, _ := uid.(int64)
	accountID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || accountID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_id"})
		return
	}
	onlyMatched := strings.EqualFold(strings.TrimSpace(c.Query("only_matched")), "true") ||
		strings.TrimSpace(c.Query("only_matched")) == "1"
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))

	items, err := h.svc.ListByAccount(c.Request.Context(), userID, accountID, onlyMatched, limit)
	if err != nil {
		mapConsoleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ConsoleDeviceNotifyHandler) Clear(c *gin.Context) {
	uid, _ := c.Get(middleware.CtxConsoleUserID)
	userID, _ := uid.(int64)
	accountID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || accountID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_id"})
		return
	}
	deleted, err := h.svc.ClearByAccount(c.Request.Context(), userID, accountID)
	if err != nil {
		mapConsoleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "deleted": deleted})
}
