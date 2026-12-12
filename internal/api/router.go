package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"kubepilot.io/kubepilot/web"
)

func NewRouter(s AppService, ready func() bool) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	h := &Handler{service: s, ready: ready}

	page := []byte(web.Index)
	serveConsole := func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	}
	r.GET("/", serveConsole)
	r.GET("/ui", serveConsole)

	r.GET("/healthz", func(c *gin.Context) { success(c, http.StatusOK, "healthy", gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if ready == nil || !ready() {
			failure(c, http.StatusServiceUnavailable, "manager cache is not ready")
			return
		}
		success(c, http.StatusOK, "ready", gin.H{"status": "ok"})
	})
	v1 := r.Group("/api/v1")
	v1.GET("/nodes", h.nodes)
	v1.GET("/namespaces/:namespace/pods", h.pods)
	apps := v1.Group("/namespaces/:namespace/apps")
	apps.POST("", h.createApp)
	apps.GET("", h.listApps)
	apps.GET("/:name", h.getApp)
	apps.PATCH("/:name/scale", h.scaleApp)
	apps.DELETE("/:name", h.deleteApp)
	return r
}
