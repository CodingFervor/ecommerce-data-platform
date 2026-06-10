package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/CodingFervor/ecommerce-data-platform/internal/cache"
	"github.com/CodingFervor/ecommerce-data-platform/internal/config"
	"github.com/CodingFervor/ecommerce-data-platform/internal/crawler"
	"github.com/CodingFervor/ecommerce-data-platform/internal/crawler/modules"
	"github.com/CodingFervor/ecommerce-data-platform/internal/database"
	"github.com/CodingFervor/ecommerce-data-platform/internal/middleware"
	"github.com/CodingFervor/ecommerce-data-platform/internal/service"
	"github.com/CodingFervor/ecommerce-data-platform/pkg/jwt"
	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

var svc *service.Context
var scheduler *crawler.Scheduler

func main() {
	cfg, err := config.Load("configs/config.yaml")
	if err != nil {
		log.Fatalf("config load error: %v", err)
	}

	logger.SetLevel(cfg.Server.Mode)
	logger.Info("starting ecommerce-data-platform")

	if err := database.Connect(cfg.Database); err != nil {
		logger.Error("database connect failed", "error", err)
		log.Fatalf("database: %v", err)
	}
	defer database.Close()

	if err := cache.Connect(cfg.Redis); err != nil {
		logger.Warn("redis connect failed, running without cache", "error", err)
	}
	defer cache.Close()

	jwt.SetSecret(cfg.JWT.Secret)
	svc = service.NewContext()

	// Start crawler scheduler
	scheduler = crawler.NewScheduler(database.DB, 5)
	schedCtx, schedCancel := context.WithCancel(context.Background())
	defer schedCancel()
	go scheduler.Start(schedCtx)

	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())
	r.Use(requestLogger())

	r.GET("/health", healthCheck)
	r.GET("/ready", readinessCheck)

	api := r.Group("/api/v1")
	{
		api.POST("/auth/login", Login)
		api.POST("/auth/register", Register)
		api.POST("/auth/refresh", RefreshToken)

		auth := api.Group("/")
		auth.Use(middleware.AuthMiddleware())
		{
			// ─── 数据源 (电商渠道) ───
			auth.GET("/sources", ListSources)
			auth.POST("/sources", CreateSource)
			auth.GET("/sources/:id", GetSource)
			auth.PUT("/sources/:id", UpdateSource)
			auth.DELETE("/sources/:id", DeleteSource)
			auth.POST("/sources/:id/test", TestSource)
			auth.POST("/sources/:id/sync", SyncSource)
			auth.GET("/sources/:id/status", SourceStatus)

			// ─── 采集任务 ───
			auth.GET("/tasks", ListTasks)
			auth.POST("/tasks", CreateTask)
			auth.GET("/tasks/:id", GetTask)
			auth.PUT("/tasks/:id", UpdateTask)
			auth.DELETE("/tasks/:id", DeleteTask)
			auth.POST("/tasks/:id/start", StartTask)
			auth.POST("/tasks/:id/pause", PauseTask)
			auth.POST("/tasks/:id/resume", ResumeTask)
			auth.POST("/tasks/:id/cancel", CancelTask)
			auth.POST("/tasks/:id/clone", CloneTask)
			auth.GET("/tasks/:id/logs", ListTaskLogs)
			auth.GET("/tasks/batch/start", BatchStartTasks)
			auth.POST("/tasks/batch/cancel", BatchCancelTasks)

			// ─── 商品数据 ───
			auth.GET("/products", ListProducts)
			auth.GET("/products/:id", GetProduct)
			auth.GET("/products/:id/price-history", PriceHistory)
			auth.GET("/products/:id/reviews", ProductReviews)
			auth.GET("/products/compare", CompareProducts)
			auth.GET("/products/trends", ProductTrends)
			auth.POST("/products/search", SearchProducts)

			// ─── 代理管理 ───
			auth.GET("/proxies/groups", ListProxyGroups)
			auth.POST("/proxies/groups", CreateProxyGroup)
			auth.PUT("/proxies/groups/:id", UpdateProxyGroup)
			auth.DELETE("/proxies/groups/:id", DeleteProxyGroup)
			auth.GET("/proxies/groups/:id/proxies", ListProxies)
			auth.POST("/proxies/groups/:id/proxies", AddProxy)
			auth.POST("/proxies/groups/:id/proxies/batch", BatchAddProxies)
			auth.DELETE("/proxies/:id", DeleteProxy)
			auth.POST("/proxies/:id/check", CheckProxy)
			auth.POST("/proxies/groups/:id/check-all", CheckAllProxies)

			// ─── 关键词监控 ───
			auth.GET("/keywords", ListKeywords)
			auth.POST("/keywords", CreateKeyword)
			auth.POST("/keywords/batch", BatchCreateKeywords)
			auth.DELETE("/keywords/:id", DeleteKeyword)
			auth.GET("/keywords/:id/ranks", KeywordRanks)
			auth.GET("/keywords/rankings", RankingsOverview)

			// ─── 数据导出 ───
			auth.GET("/exports", ListExports)
			auth.POST("/exports", CreateExport)
			auth.GET("/exports/:id", GetExport)
			auth.DELETE("/exports/:id", DeleteExport)
			auth.GET("/exports/:id/download", DownloadExport)

			// ─── 告警规则 ───
			auth.GET("/alerts/rules", ListAlertRules)
			auth.POST("/alerts/rules", CreateAlertRule)
			auth.PUT("/alerts/rules/:id", UpdateAlertRule)
			auth.DELETE("/alerts/rules/:id", DeleteAlertRule)
			auth.GET("/alerts/events", ListAlertEvents)
			auth.POST("/alerts/events/:id/ack", AckAlert)
			auth.POST("/alerts/events/:id/resolve", ResolveAlert)

			// ─── 仪表板 & 分析 ───
			auth.GET("/dashboard", Dashboard)
			auth.GET("/analytics/platforms", PlatformAnalytics)
			auth.GET("/analytics/prices", PriceAnalytics)
			auth.GET("/analytics/sales", SalesAnalytics)
			auth.GET("/analytics/sellers", SellerAnalytics)
			auth.GET("/analytics/tasks", TaskAnalytics)
			auth.GET("/analytics/categories", CategoryAnalytics)

			// ─── 系统管理 ───
			auth.GET("/tenants", ListTenants)
			auth.POST("/tenants", CreateTenant)
			auth.GET("/users", ListUsers)
			auth.POST("/users", CreateUser)

			// ─── 抓取模块 ───
			auth.GET("/modules", ListModules)
			auth.GET("/modules/:id", GetModule)
			auth.POST("/modules/:id/execute", ExecuteModule)

			// ─── 反检测系统 ───
			auth.GET("/antidetect/stats", AntiDetectStats)
			auth.POST("/antidetect/rotate", AntiDetectRotate)
			auth.POST("/antidetect/config", AntiDetectUpdateConfig)
		}
	}

	addr := ":" + strconv.Itoa(cfg.Server.Port)
	srv := &http.Server{Addr: addr, Handler: r}
	go func() {
		logger.Info("server listening", "port", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.Info("shutting down server...")
	scheduler.Stop()
	schedCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("forced shutdown", "error", err)
	}
	logger.Info("server exited")
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Info(fmt.Sprintf("%s %s %d", c.Request.Method, c.Request.URL.Path, c.Writer.Status()),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency", time.Since(start).String(),
			"ip", c.ClientIP(),
		)
	}
}

func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().Format(time.RFC3339)})
}

func readinessCheck(c *gin.Context) {
	status := svc.HealthCheck()
	code := http.StatusOK
	for _, v := range status {
		if v != "healthy" {
			code = http.StatusServiceUnavailable
			break
		}
	}
	c.JSON(code, gin.H{"checks": status})
}

// ═══════════════════════════════════════════
//  Auth
// ═══════════════════════════════════════════

func Login(c *gin.Context)        { c.JSON(http.StatusOK, gin.H{"message": "login"}) }
func Register(c *gin.Context)     { c.JSON(http.StatusCreated, gin.H{"message": "registered"}) }
func RefreshToken(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"token": "new-token"}) }

// ═══════════════════════════════════════════
//  Data Sources
// ═══════════════════════════════════════════

func ListSources(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateSource(c *gin.Context)  { c.JSON(http.StatusCreated, gin.H{"message": "source created"}) }
func GetSource(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": gin.H{}}) }
func UpdateSource(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"message": "source updated"}) }
func DeleteSource(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"message": "source deleted"}) }
func TestSource(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"data": gin.H{"connected": true, "latency_ms": 120}}) }
func SyncSource(c *gin.Context)    { c.JSON(http.StatusCreated, gin.H{"message": "sync started"}) }
func SourceStatus(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "active", "last_sync": "2026-06-10T12:00:00Z"}}) }

// ═══════════════════════════════════════════
//  Crawl Tasks
// ═══════════════════════════════════════════

func ListTasks(c *gin.Context)        { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateTask(c *gin.Context)       { c.JSON(http.StatusCreated, gin.H{"message": "task created"}) }
func GetTask(c *gin.Context)          { c.JSON(http.StatusOK, gin.H{"data": gin.H{}}) }
func UpdateTask(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"message": "task updated"}) }
func DeleteTask(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"message": "task deleted"}) }
func StartTask(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := scheduler.StartTask(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "task started", "task_id": id})
}
func PauseTask(c *gin.Context)        { c.JSON(http.StatusOK, gin.H{"message": "task paused"}) }
func ResumeTask(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"message": "task resumed"}) }
func CancelTask(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	scheduler.CancelTask(id)
	c.JSON(http.StatusOK, gin.H{"message": "task cancelled", "task_id": id})
}
func CloneTask(c *gin.Context)        { c.JSON(http.StatusCreated, gin.H{"message": "task cloned"}) }
func ListTaskLogs(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func BatchStartTasks(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"message": "batch started"}) }
func BatchCancelTasks(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "batch cancelled"}) }

// ═══════════════════════════════════════════
//  Products
// ═══════════════════════════════════════════

func ListProducts(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func GetProduct(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"data": gin.H{}}) }
func PriceHistory(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func ProductReviews(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CompareProducts(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func ProductTrends(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func SearchProducts(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }

// ═══════════════════════════════════════════
//  Proxy Management
// ═══════════════════════════════════════════

func ListProxyGroups(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateProxyGroup(c *gin.Context)  { c.JSON(http.StatusCreated, gin.H{"message": "proxy group created"}) }
func UpdateProxyGroup(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"message": "proxy group updated"}) }
func DeleteProxyGroup(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"message": "proxy group deleted"}) }
func ListProxies(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func AddProxy(c *gin.Context)          { c.JSON(http.StatusCreated, gin.H{"message": "proxy added"}) }
func BatchAddProxies(c *gin.Context)   { c.JSON(http.StatusCreated, gin.H{"message": "proxies batch added"}) }
func DeleteProxy(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"message": "proxy deleted"}) }
func CheckProxy(c *gin.Context)        { c.JSON(http.StatusOK, gin.H{"data": gin.H{"alive": true, "speed_ms": 200}}) }
func CheckAllProxies(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"message": "checking all proxies"}) }

// ═══════════════════════════════════════════
//  Keywords & Rankings
// ═══════════════════════════════════════════

func ListKeywords(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateKeyword(c *gin.Context)      { c.JSON(http.StatusCreated, gin.H{"message": "keyword created"}) }
func BatchCreateKeywords(c *gin.Context){ c.JSON(http.StatusCreated, gin.H{"message": "keywords batch created"}) }
func DeleteKeyword(c *gin.Context)      { c.JSON(http.StatusOK, gin.H{"message": "keyword deleted"}) }
func KeywordRanks(c *gin.Context)       { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func RankingsOverview(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }

// ═══════════════════════════════════════════
//  Exports
// ═══════════════════════════════════════════

func ListExports(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateExport(c *gin.Context)   { c.JSON(http.StatusCreated, gin.H{"message": "export created"}) }
func GetExport(c *gin.Context)      { c.JSON(http.StatusOK, gin.H{"data": gin.H{}}) }
func DeleteExport(c *gin.Context)   { c.JSON(http.StatusOK, gin.H{"message": "export deleted"}) }
func DownloadExport(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"url": "/downloads/export_001.csv"}) }

// ═══════════════════════════════════════════
//  Alerts
// ═══════════════════════════════════════════

func ListAlertRules(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateAlertRule(c *gin.Context) { c.JSON(http.StatusCreated, gin.H{"message": "alert rule created"}) }
func UpdateAlertRule(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "alert rule updated"}) }
func DeleteAlertRule(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "alert rule deleted"}) }
func ListAlertEvents(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func AckAlert(c *gin.Context)        { c.JSON(http.StatusOK, gin.H{"message": "alert acknowledged"}) }
func ResolveAlert(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"message": "alert resolved"}) }

// ═══════════════════════════════════════════
//  Dashboard & Analytics
// ═══════════════════════════════════════════

func Dashboard(c *gin.Context)          { c.JSON(http.StatusOK, gin.H{"data": gin.H{}}) }
func PlatformAnalytics(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func PriceAnalytics(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func SalesAnalytics(c *gin.Context)     { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func SellerAnalytics(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func TaskAnalytics(c *gin.Context)      { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CategoryAnalytics(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }

// ═══════════════════════════════════════════
//  System
// ═══════════════════════════════════════════

func ListTenants(c *gin.Context)  { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateTenant(c *gin.Context) { c.JSON(http.StatusCreated, gin.H{"message": "tenant created"}) }
func ListUsers(c *gin.Context)    { c.JSON(http.StatusOK, gin.H{"data": []gin.H{}}) }
func CreateUser(c *gin.Context)   { c.JSON(http.StatusCreated, gin.H{"message": "user created"}) }

// ═══════════════════════════════════════════
//  Crawl Modules
// ═══════════════════════════════════════════

func ListModules(c *gin.Context) {
	list := modules.ModuleList()
	c.JSON(http.StatusOK, gin.H{"data": list, "total": len(list)})
}

func GetModule(c *gin.Context) {
	id := c.Param("id")
	m, ok := modules.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"id":          m.ID(),
		"name":        m.Name(),
		"category":    m.Category(),
		"description": m.Description(),
	}})
}

func ExecuteModule(c *gin.Context) {
	id := c.Param("id")
	m, ok := modules.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}
	var req struct {
		Keywords   []string               `json:"keywords"`
		URLs       []string               `json:"urls"`
		MaxPages   int                    `json:"max_pages"`
		MaxItems   int                    `json:"max_items"`
		CategoryID string                 `json:"category_id"`
		Extra      map[string]interface{} `json:"extra"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.MaxPages == 0 {
		req.MaxPages = 5
	}
	if req.MaxItems == 0 {
		req.MaxItems = 100
	}

	params := &modules.ModuleParams{
		Keywords:   req.Keywords,
		URLs:       req.URLs,
		MaxPages:   req.MaxPages,
		MaxItems:   req.MaxItems,
		CategoryID: req.CategoryID,
		Extra:      req.Extra,
	}
	result, err := m.Execute(c.Request.Context(), params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

// ═══════════════════════════════════════════
//  Anti-Detection System
// ═══════════════════════════════════════════

func AntiDetectStats(c *gin.Context) {
	stats := scheduler.Engine().AntiDetectStats()
	c.JSON(http.StatusOK, gin.H{"data": stats})
}

func AntiDetectRotate(c *gin.Context) {
	scheduler.Engine().GetAntiDetect().RotateAll()
	c.JSON(http.StatusOK, gin.H{"message": "identity rotated"})
}

func AntiDetectUpdateConfig(c *gin.Context) {
	var req struct {
		Mode            string `json:"mode"`
		RequestsPerHour int    `json:"requests_per_hour"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ad := scheduler.Engine().GetAntiDetect()
	if ad != nil {
		if req.Mode != "" {
			switch req.Mode {
			case "stealth":
				*ad = *NewAntiDetect(StealthAntiDetectConfig())
			case "fast":
				*ad = *NewAntiDetect(FastAntiDetectConfig())
			default:
				*ad = *NewAntiDetect(DefaultAntiDetectConfig())
			}
		}
		c.JSON(http.StatusOK, gin.H{"message": "anti-detect config updated", "mode": req.Mode})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "anti-detect not enabled"})
}
