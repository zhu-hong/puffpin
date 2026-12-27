package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/usecase/linespeed"
)

type lineMeasurer interface {
	RunLine(context.Context, string, int) (bfzy.LineResult, error)
	Latest() (bfzy.SpeedReport, error)
}

type lineDTO struct {
	ID      int    `json:"id"`
	URL     string `json:"url"`
	Ms      *int64 `json:"ms,omitempty"`
	Failure string `json:"failure,omitempty"`
}

type speedDTO struct {
	MeasuredAt *time.Time `json:"measuredAt"`
	FastestURL string     `json:"fastestUrl"`
	Results    []lineDTO  `json:"results"`
}

func registerLineSpeedRoutes(engine *gin.Engine, deps Deps) {
	engine.GET("/api/bf/speed", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		report, err := deps.LineSpeed.Latest()
		if err != nil {
			log.Printf("读取测速记录失败: %v", err)
			abortWithError(c, http.StatusInternalServerError, CodeInternal, "读取测速记录失败")
			return
		}
		dto := speedDTO{FastestURL: report.FastestURL(), Results: make([]lineDTO, len(report.Ranked))}
		if !report.MeasuredAt.IsZero() {
			dto.MeasuredAt = &report.MeasuredAt
		}
		for i, r := range report.Ranked {
			dto.Results[i] = lineDTO{ID: r.ID, URL: bfzy.LineURL(r.ID), Failure: r.Failure}
			if r.Failure == "" {
				dto.Results[i].Ms = &r.Milliseconds
			}
		}
		c.JSON(http.StatusOK, dto)
	})
	engine.POST("/api/bf/speed/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		run := c.Query("run")
		if err != nil || len(run) > 64 {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "无效线路或轮次")
			return
		}
		result, err := deps.LineSpeed.RunLine(c.Request.Context(), run, id)
		if errors.Is(err, linespeed.ErrInvalidLine) {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "无效线路")
			return
		}
		if err != nil {
			if c.Request.Context().Err() != nil {
				return
			}
			log.Printf("保存测速结果失败: %v", err)
			abortWithError(c, http.StatusInternalServerError, CodeInternal, "保存测速结果失败")
			return
		}
		if result.Failure != "" {
			c.JSON(http.StatusOK, gin.H{"failure": result.Failure})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ms": result.Milliseconds})
	})
}
