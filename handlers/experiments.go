package handlers

import (
	"LabPanel/service"
	"github.com/gin-gonic/gin"
	"log"
	"net"
	"net/http"
	"strings"
)

func ExperimentRoutes(api, auth *gin.RouterGroup, addr net.Addr) {
	auth.GET("/experiments/active", func(c *gin.Context) {
		runs, err := service.Experiments(true)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		links := map[int]gin.H{}
		for _, r := range runs {
			links[r.PID] = gin.H{"id": r.ID, "name": r.Name, "container": r.Container}
		}
		c.JSON(200, links)
	})
	auth.GET("/experiments", func(c *gin.Context) {
		runs, err := service.Experiments(false)
		if err != nil {
			c.JSON(500, gin.H{"error": "实验读取失败"})
			return
		}
		c.JSON(200, runs)
	})
	auth.PUT("/experiments/:id/note", func(c *gin.Context) {
		var body struct {
			Note string `json:"note"`
		}
		if c.ShouldBindJSON(&body) != nil || len([]rune(body.Note)) > 200 {
			c.AbortWithStatus(400)
			return
		}
		if service.SaveNote(c.Param("id"), body.Note) != nil {
			c.AbortWithStatus(500)
			return
		}
		c.Status(204)
	})
	auth.POST("/experiments/ticket", func(c *gin.Context) {
		targets, err := service.Targets(addr)
		if err != nil || len(targets) == 0 {
			c.JSON(503, gin.H{"error": "未找到可用的容器网桥"})
			return
		}
		seen := make(map[string]bool)
		endpoints := []string{}
		for _, target := range targets {
			if !seen[target.Endpoint] {
				endpoints = append(endpoints, target.Endpoint)
				seen[target.Endpoint] = true
			}
		}
		token, expires, err := service.Issue(targets)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(200, gin.H{"token": token, "expires": expires, "endpoints": endpoints})
	})
	api.POST("/experiments/report", func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || (len(auth) != 29 && len(auth) != 71) {
			c.JSON(401, gin.H{"code": "credential_format", "error": "请完整提供 Authorization: Bearer 凭据"})
			return
		}
		ip, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			c.AbortWithStatus(403)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
		var input service.Experiment
		if c.ShouldBindJSON(&input) != nil {
			c.AbortWithStatus(400)
			return
		}
		id, err := service.Report(auth[7:], ip, input)
		switch err {
		case nil:
			c.JSON(200, gin.H{"id": id})
		case service.Denied, service.ExpiredTicket, service.UnknownTicket:
			code := map[error]string{service.Denied: "source_mismatch", service.ExpiredTicket: "ticket_expired", service.UnknownTicket: "ticket_unknown"}[err]
			log.Printf("experiment report rejected code=%s source=%s", code, ip)
			c.JSON(403, gin.H{"error": err.Error(), "code": code})
		case service.Invalid:
			c.JSON(400, gin.H{"error": err.Error()})
		case service.Conflict:
			c.JSON(409, gin.H{"error": err.Error()})
		default:
			c.AbortWithStatus(500)
		}
	})
}
