package handlers

import (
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
func CompanionRouter(origin string) (*gin.Engine, error) {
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
		ResponseHeaderTimeout: 90 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   12,
	}
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(upstream)
			req.Out.Header.Del("Cookie")
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Del("Access-Control-Allow-Origin")
			response.Header.Del("Access-Control-Allow-Credentials")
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
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		}
	})
	router.Static("/assets", "./frontend/dist/assets")
	router.GET("/", func(c *gin.Context) { c.File("./frontend/dist/index.html") })
	router.HEAD("/", func(c *gin.Context) { c.File("./frontend/dist/index.html") })
	api := router.Group("/api")
	api.GET("/version", GetAppVersion)
	api.POST("/login", forward)
	for _, path := range []string{
		"/public-config", "/system-settings", "/host/metrics", "/gpu/monitor",
		"/experiments", "/experiments/reporting", "/experiments/skill",
		"/lxc/metrics", "/lxc/list",
	} {
		api.GET(path, forward)
	}
	api.PUT("/experiments/:id/note", forward)
	api.PUT("/experiments/reporting", forward)
	api.PUT("/system-settings/title", forward)
	api.PUT("/system-settings/account", forward)
	api.POST("/lxc/start", forward)
	api.POST("/lxc/stop", forward)

	// Update operations must target this checkout. Verify each request with
	// the host before dispatch, without copying its JWT secret or password hash.
	updates := api.Group("/system-update", func(c *gin.Context) {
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
	updates.POST("/probe", ProbeSystemUpdate)
	updates.POST("/check", CheckSystemUpdate)
	updates.POST("/apply", ApplySystemUpdate)
	return router, nil
}
