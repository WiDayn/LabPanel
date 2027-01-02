package handlers

import (
	"LabPanel/service"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// CompanionRouter serves the preview beside the host panel. Only the original
// process owns the metrics store, experiment listener and FRP reconciliation.
func CompanionRouter(origin string, history *service.StageHistory) (*gin.Engine, error) {
	upstream, err := url.Parse(origin)
	if err != nil || upstream.Scheme != "http" || upstream.Hostname() != "127.0.0.1" ||
		upstream.User != nil || upstream.Path != "" || upstream.RawQuery != "" || upstream.Fragment != "" {
		return nil, errors.New("LABPANEL_UPSTREAM must be a loopback HTTP origin")
	}
	port, err := strconv.Atoi(upstream.Port())
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) == os.Getenv("PORT") {
		return nil, errors.New("invalid companion upstream port")
	}

	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		ResponseHeaderTimeout: 5 * time.Minute,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   12,
	}
	board := service.BoardEstimator{History: history}
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(upstream)
			req.Out.Header.Del("Cookie")
			if req.Out.URL.Path == "/api/experiments" {
				req.Out.Header.Set("Accept-Encoding", "identity")
			}
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Del("Access-Control-Allow-Origin")
			response.Header.Del("Access-Control-Allow-Credentials")
			if response.Request.URL.Path == "/api/experiments" && response.StatusCode == http.StatusOK {
				return estimateBoardResponse(response, &board)
			}
			return nil
		},
	}
	forward := func(c *gin.Context) { proxy.ServeHTTP(c.Writer, c.Request) }

	router := gin.New()
	router.Use(gin.Recovery(), func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Cache-Control", "no-store")
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			limit := int64(64 << 10)
			switch c.FullPath() {
			case "/api/upload/image":
				limit = 17 << 20 // 16 MiB image plus multipart headers
			case "/api/documents", "/api/lxc/config", "/api/config":
				limit = 16 << 20
			}
			if c.Request.ContentLength > limit {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "提交内容过大"})
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
	})
	router.Static("/assets", "./frontend/dist/assets")
	router.GET("/", func(c *gin.Context) { c.File("./frontend/dist/index.html") })
	router.HEAD("/", func(c *gin.Context) { c.File("./frontend/dist/index.html") })
	for _, path := range []string{"/login", "/dashboard", "/port-forwards", "/overview", "/gpu-monitor", "/lxc", "/lxc-monitor", "/docker", "/document", "/settings", "/experiments"} {
		router.GET(path, func(c *gin.Context) { c.File("./frontend/dist/index.html") })
	}
	api := router.Group("/api")
	api.GET("/version", GetAppVersion)
	api.POST("/login", forward)
	api.GET("/public-config", forward)
	api.GET("/uploads/:filename", forward)
	api.HEAD("/uploads/:filename", forward)
	ManagementRoutes(api, forward)
	api.GET("/experiments", forward)
	api.GET("/experiments/active", forward)
	api.GET("/experiments/reporting", forward)
	api.PUT("/experiments/:id/note", forward)
	api.PUT("/experiments/reporting", forward)

	// Updates and reporting guides must target this checkout. Verify each request with
	// the host before dispatch, without copying its JWT secret or password hash.
	local := api.Group("", func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/system-settings", nil)
		if err != nil {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		req.Header.Set("Authorization", auth)
		response, err := transport.RoundTrip(req)
		if err != nil {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
				c.AbortWithStatus(response.StatusCode)
			} else {
				c.AbortWithStatus(http.StatusBadGateway)
			}
			return
		}
		var account struct {
			Username string `json:"username"`
		}
		if json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&account) != nil || account.Username == "" {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
	})
	UpdateRoutes(local)
	guideRoutes(local, companionGuideOrigin(os.Getenv("PORT")))
	return router, nil
}

// The shared 1.3 host supplies raw counters and the original stage baseline.
// Keep the smoothed rates here so all browser sessions see the same estimate.
func estimateBoardResponse(response *http.Response, board *service.BoardEstimator) error {
	defer response.Body.Close()
	var runs []service.Experiment
	if err := json.NewDecoder(response.Body).Decode(&runs); err != nil {
		return err
	}
	board.Apply(runs)
	body, err := json.Marshal(runs)
	if err != nil {
		return err
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))
	response.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return nil
}
