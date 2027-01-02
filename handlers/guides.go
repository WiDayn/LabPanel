package handlers

import (
	"LabPanel/service"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed labpanel/PROMPT.md
var promptTemplate string

//go:embed labpanel/SKILL.md
var skillTemplate string

type guideBundle struct {
	Prompt   string `json:"prompt"`
	Skill    string `json:"skill"`
	Revision string `json:"revision"`
}

func companionGuideOrigin(port string) string {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "http://" + reportingHost
	}
	return "http://" + net.JoinHostPort(reportingHost, port)
}

func guides(origin string) guideBundle {
	doc := guideBundle{
		Prompt: strings.ReplaceAll(promptTemplate, "{{guides}}", origin),
		Skill:  strings.ReplaceAll(skillTemplate, "{{guides}}", origin),
	}
	doc.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(doc.Prompt+"\x00"+doc.Skill)))
	return doc
}

func (doc guideBundle) serve(name string) gin.HandlerFunc {
	var payload []byte
	mime := "text/markdown; charset=utf-8"
	switch name {
	case "PROMPT.md":
		payload = []byte(doc.Prompt)
	case "SKILL.md":
		payload = []byte(doc.Skill)
	default:
		mime = "application/json; charset=utf-8"
		payload, _ = json.Marshal(doc)
	}
	return func(c *gin.Context) {
		c.Header("ETag", strconv.Quote(doc.Revision))
		c.Header("Content-Type", mime)
		c.Header("Cache-Control", "private, no-cache")
		c.Header("X-Content-Type-Options", "nosniff")
		http.ServeContent(c.Writer, c.Request, name, time.Time{}, bytes.NewReader(payload))
	}
}

func guideRoutes(group *gin.RouterGroup, origin string) {
	doc := guides(origin)
	group.GET("/experiments/instructions", doc.serve("instructions.json"))
	group.GET("/experiments/prompt", doc.serve("PROMPT.md"))
	group.GET("/experiments/skill", doc.serve("SKILL.md"))
}

func publicGuides(group *gin.RouterGroup, origin string) {
	doc := guides(origin)
	group.GET("/", doc.serve("SKILL.md"))
	for _, file := range []string{"instructions.json", "SKILL.md", "PROMPT.md"} {
		group.GET("/"+file, doc.serve(file))
	}
}

// A companion cannot replace the host's port 80 listener. Serve only the
// versioned text bundle on its reserved bridge address, never the admin API.
func bridgeGuides(port string) http.Handler {
	r := gin.New()
	r.Use(gin.Recovery(), func(c *gin.Context) {
		if c.Request.Host != net.JoinHostPort(reportingHost, port) || c.GetHeader("Origin") != "" {
			c.AbortWithStatus(http.StatusForbidden)
		}
	})
	publicGuides(&r.RouterGroup, companionGuideOrigin(port))
	return r
}

func guideAddress(ctx context.Context) string {
	device, err := net.InterfaceByName(service.ReportingBridge)
	if err != nil {
		return ""
	}
	addrs, _ := device.Addrs()
	for _, addr := range addrs {
		subnet, ok := addr.(*net.IPNet)
		if !ok || subnet.IP.To4() == nil || !subnet.IP.IsPrivate() {
			continue
		}
		if prefix, _ := subnet.Mask.Size(); prefix == 32 {
			continue
		}
		ips, err := bridgeDNS(ctx, subnet.IP.String())
		if err == nil && len(ips) == 1 && subnet.Contains(ips[0]) && service.ReportingAddressPresent(ips[0].String()) {
			return ips[0].String()
		}
	}
	return ""
}

// Retry after boot if LXD or the host gateway starts later than the panel.
func StartCompanionGuides(port string) func() {
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		var listener net.Listener
		var bound string
		for {
			check, cancel := context.WithTimeout(ctx, 3*time.Second)
			address := guideAddress(check)
			cancel()
			if address != bound && listener != nil {
				listener.Close()
				listener, bound = nil, ""
			}
			if address != "" && listener == nil {
				l, err := net.Listen("tcp4", net.JoinHostPort(address, port))
				if err != nil {
					log.Printf("Preview 上报规范监听失败: %v", err)
				} else {
					listener, bound = l, address
					server := &http.Server{Handler: bridgeGuides(port), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16384}
					go server.Serve(l)
				}
			}
			select {
			case <-ctx.Done():
				if listener != nil {
					listener.Close()
				}
				return
			case <-tick.C:
			}
		}
	}()
	return func() { stop(); <-done }
}
