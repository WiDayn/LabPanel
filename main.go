package main

import (
	"LabPanel/config"
	"LabPanel/handlers"
	"LabPanel/middleware"
	"LabPanel/service"
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	if upstream := os.Getenv("LABPANEL_UPSTREAM"); upstream != "" && len(os.Args) == 1 {
		port := os.Getenv("PORT")
		if port == "" {
			log.Fatal("PORT is required for the companion service")
		}
		history, stopHistory := service.StartStageHistory(os.Getenv("LABPANEL_STAGE_SOURCE"), "data/experiment-stages.json")
		defer stopHistory()
		router, err := handlers.CompanionRouter(upstream, history)
		if err != nil {
			log.Fatal(err)
		}
		listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
		if err != nil {
			log.Fatal(err)
		}
		stopGuides := handlers.StartCompanionGuides(port)
		defer stopGuides()
		serve(listener, router)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "hash-password" {
		hashedPassword, err := config.HashPassword(os.Args[2])
		if err != nil {
			log.Fatalf("生成密码哈希失败: %v", err)
		}
		fmt.Println(hashedPassword)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "migrate-config" {
		if _, err := config.Load(); err != nil {
			log.Fatalf("迁移配置失败: %v", err)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	if err := service.CheckFRPUpgrade(cfg); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "check-frp-upgrade" {
		return
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(cfg.ListenAddress, cfg.Port))
	if err != nil {
		log.Fatalf("监听面板端口失败: %v", err)
	}
	defer listener.Close()
	service.StartFRPReconciliation(cfg)
	if err := service.InitMetricsStore(cfg.MetricsDBPath, cfg.MetricsRetentionDays); err != nil {
		log.Fatalf("初始化监控数据存储失败: %v", err)
	}
	if err := service.InitExperiments(); err != nil {
		log.Fatal(err)
	}
	service.StartMetricsCleanup()
	service.GetLxcMetricsService().Start()
	service.GetGPUMonitorService().Start()
	service.GetHostMetricsService().Start()

	gateway := handlers.NewGateway()
	defer gateway.Close()
	r := gin.Default()

	// CORS 中间件
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	// 静态文件服务 - 服务 dist 目录下的所有静态资源
	r.Static("/assets", "./frontend/dist/assets")
	r.StaticFile("/favicon.ico", "./frontend/dist/favicon.ico")
	r.StaticFile("/vite.svg", "./frontend/dist/vite.svg")

	// 上传文件静态服务
	r.Static("/api/uploads", cfg.UploadPath)

	// API 路由必须在 NoRoute 之前定义

	// API 路由
	api := r.Group("/api")
	{
		api.GET("/public-config", handlers.GetPublicConfig)
		api.GET("/version", handlers.GetAppVersion)
		api.POST("/login", handlers.Login)

		// 需要鉴权的路由
		auth := api.Group("")
		auth.Use(middleware.AuthMiddleware())
		handlers.ExperimentRoutes(auth, gateway)
		handlers.ManagementRoutes(auth, nil)
		handlers.UpdateRoutes(auth)

	}

	// SPA 路由 - 所有非 API 请求返回 index.html
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		// 如果是 API 请求，返回 404
		if len(path) >= 4 && path[:4] == "/api" {
			c.JSON(404, gin.H{"error": "API endpoint not found"})
			return
		}
		// 其他请求返回 index.html（用于 Vue Router）
		serveIndexHTML(c)
	})

	serve(listener, r)
}

func serve(listener net.Listener, r http.Handler) {
	log.Printf("服务器启动在 %s", listener.Addr())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Handler: r, ReadHeaderTimeout: 10 * time.Second}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("关闭 HTTP 服务失败: %v", err)
		}
	}()
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("服务器运行失败: %v", err)
	}
	stop()
	<-shutdownDone
}

func serveIndexHTML(c *gin.Context) {
	data, err := os.ReadFile("./frontend/dist/index.html")
	if err != nil {
		c.File("./frontend/dist/index.html")
		return
	}

	appTitle := "LabPanel 管理面板"
	if cfg, err := config.Load(); err == nil {
		appTitle = cfg.AppTitle
	}
	title := html.EscapeString(appTitle)
	content := strings.ReplaceAll(string(data), "%APP_TITLE%", title)
	content = strings.Replace(content, "<title>LabPanel 管理面板</title>", "<title>"+title+"</title>", 1)
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(content))
}
