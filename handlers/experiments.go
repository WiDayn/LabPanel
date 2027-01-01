package handlers

import (
	"LabPanel/service"
	"github.com/gin-gonic/gin"
)

func ExperimentRoutes(auth *gin.RouterGroup, gateway *Gateway) {
	auth.GET("/experiments/active", func(c *gin.Context) {
		runs, err := service.Experiments(true)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		links := map[int]gin.H{}
		for _, r := range runs {
			for _, process := range r.Processes {
				links[process.PID] = gin.H{"id": r.ID, "name": r.Name, "container": r.Container}
			}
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
	auth.GET("/experiments/skill", func(c *gin.Context) { c.Data(200, "text/markdown; charset=utf-8", skill) })
	auth.GET("/experiments/reporting", func(c *gin.Context) {
		c.JSON(200, gateway.status(c.Query("check") == "1"))
	})
	auth.PUT("/experiments/reporting", func(c *gin.Context) {
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if c.ShouldBindJSON(&body) != nil || body.Enabled == nil {
			c.AbortWithStatus(400)
			return
		}
		if err := gateway.set(*body.Enabled); err != nil {
			c.JSON(503, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gateway.status(true))
	})
}
