package handlers

import (
	"LabPanel/service"
	"context"
	_ "embed"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed labpanel/SKILL.md
var skill []byte

const (
	reportingHost      = "kanban.lab-panel.lxd"
	reportingPort      = "27707"
	reportingAuthority = reportingHost + ":" + reportingPort
)

type Gateway struct {
	mu      sync.Mutex
	enabled bool
	server  *http.Server
	problem string
	stop    chan struct{}
	peers   service.ReporterLookup
}

func NewGateway() *Gateway {
	g := &Gateway{stop: make(chan struct{})}
	enabled, err := service.ReportingEnabled()
	if err != nil {
		log.Printf("读取实验上报设置失败: %v", err)
	}
	g.enabled = enabled
	g.reconcile()
	go func() {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-g.stop:
				return
			case <-tick.C:
				g.reconcile()
			}
		}
	}()
	return g
}

func bridgeAddress() (string, error) {
	iface, err := net.InterfaceByName(service.ReportingBridge)
	if err != nil {
		return "", err
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			return net.JoinHostPort(n.IP.String(), reportingPort), nil
		}
	}
	return "", errors.New("lxdbr0 缺少 IPv4 地址")
}

func (g *Gateway) reconcile() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.enabled {
		if err := g.listen(); err != nil {
			g.problem = err.Error()
		}
	}
}

func bridgeDNS(ctx context.Context, host string) ([]net.IP, error) {
	resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(host, "53"))
	}}
	return resolver.LookupIP(ctx, "ip4", reportingHost+".")
}

func ensureReportingDNS(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	ips, err := bridgeDNS(ctx, host)
	cancel()
	if err == nil && len(ips) > 0 {
		if len(ips) == 1 && ips[0].String() == host {
			return nil
		}
		return errors.New("kanban.lab-panel.lxd 已解析到其他地址，请检查网桥 DNS")
	}
	return service.EnsureBridgeRecord(reportingHost)
}

func (g *Gateway) listen() error {
	addr, err := bridgeAddress()
	if g.server != nil && g.server.Addr != addr {
		g.shutdown()
	}
	if err != nil {
		return err
	}
	if g.server != nil {
		return nil
	}
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	if err := ensureReportingDNS(addr); err != nil {
		listener.Close()
		return err
	}
	server := &http.Server{Addr: addr, Handler: g.routes(), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	g.server = server
	g.problem = ""
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.server == server {
				g.problem = err.Error()
				g.server = nil
			}
		}
	}()
	return nil
}

func (g *Gateway) shutdown() {
	if g.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := g.server.Shutdown(ctx); err != nil {
			g.server.Close()
		}
		g.server = nil
	}
}

func (g *Gateway) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	close(g.stop)
	g.enabled = false
	g.shutdown()
}

func (g *Gateway) set(enabled bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if enabled {
		if err := g.listen(); err != nil {
			return err
		}
	}
	if err := service.SetReporting(enabled); err != nil {
		if !g.enabled {
			g.shutdown()
		}
		return err
	}
	g.enabled = enabled
	if !enabled {
		g.shutdown()
		g.problem = ""
	}
	return nil
}

func (g *Gateway) status(check bool) gin.H {
	g.mu.Lock()
	result := gin.H{"enabled": g.enabled, "listening": g.server != nil, "error": g.problem, "host": reportingAuthority}
	if !check || g.server == nil {
		g.mu.Unlock()
		return result
	}
	addr := g.server.Addr
	g.mu.Unlock()
	host, _, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := bridgeDNS(ctx, host)
	result["dns"] = err == nil && len(ips) == 1 && ips[0].String() == host
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/health", nil)
	req.Host = reportingAuthority
	transport := &http.Transport{DisableKeepAlives: true}
	response, err := transport.RoundTrip(req)
	result["health"] = err == nil && response.StatusCode == 200
	if response != nil {
		response.Body.Close()
	}
	return result
}

func (g *Gateway) routes() http.Handler {
	r := gin.New()
	r.Use(gin.Recovery(), func(c *gin.Context) {
		if (c.Request.Host != reportingHost && c.Request.Host != reportingAuthority) || c.GetHeader("Origin") != "" {
			c.AbortWithStatus(403)
		}
	})
	r.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"service": "labpanel", "api": "v1"}) })
	r.GET("/", func(c *gin.Context) {
		c.String(200, "LabPanel 实验上报 · http://%s/SKILL.md\n", reportingAuthority)
	})
	r.GET("/SKILL.md", func(c *gin.Context) { c.Data(200, "text/markdown; charset=utf-8", skill) })
	api := r.Group("/api/v1")
	api.Use(func(c *gin.Context) {
		local, _ := c.Request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		peer, err := g.peers.Resolve(c.Request.Context(), c.Request.RemoteAddr, local)
		if err != nil {
			if errors.Is(err, service.Denied) {
				c.AbortWithStatusJSON(403, gin.H{"error": err.Error()})
			} else {
				c.AbortWithStatusJSON(503, gin.H{"error": "容器身份查询失败"})
			}
			return
		}
		c.Set("peer", peer)
	})
	api.GET("/status", func(c *gin.Context) {
		id, err := strconv.ParseInt(c.DefaultQuery("id", "0"), 10, 64)
		if err != nil || id < 0 {
			c.AbortWithStatus(400)
			return
		}
		runs, err := service.ContainerExperiments(c.MustGet("peer").(service.Reporter), id)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		c.JSON(200, runs)
	})
	for _, action := range []string{"register", "progress", "finish"} {
		api.POST("/"+action, reportRequest)
	}
	return r
}

func reportRequest(c *gin.Context) {
	if c.ContentType() != "application/json" {
		c.AbortWithStatus(415)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input service.Experiment
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "请发送有效 JSON，最多 16 KiB"})
		return
	}
	peer := c.MustGet("peer").(service.Reporter)
	var id int64
	var err error
	switch c.FullPath() {
	case "/api/v1/register":
		id, err = service.RegisterExperiment(peer, input)
	case "/api/v1/progress", "/api/v1/finish":
		if input.ID <= 0 || (c.FullPath() == "/api/v1/progress") != (input.State == "运行中") {
			err = service.Invalid
		} else {
			id, err = service.UpdateExperiment(peer, input.ID, input.Progress)
		}
	}
	switch err {
	case nil:
		c.JSON(200, gin.H{"id": id})
	case service.Denied:
		c.JSON(403, gin.H{"error": "实验不存在或不属于本容器"})
	case service.Invalid:
		c.JSON(400, gin.H{"error": err.Error()})
	case service.Conflict:
		c.JSON(409, gin.H{"error": err.Error()})
	default:
		log.Printf("experiment write failed: %v", err)
		c.AbortWithStatus(500)
	}
}
