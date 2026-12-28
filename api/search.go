package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"local/puffpin/internal/usecase/bfsearch"
	"local/puffpin/internal/usecase/daily"
)

type searcher interface {
	Search(context.Context, string, int) (bfsearch.Page, error)
}

type dailyProvider interface {
	Today(context.Context) (daily.Movie, error)
}

type searchItem struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Picture  string `json:"picture"`
	Year     string `json:"year"`
	Area     string `json:"area"`
	Category string `json:"category"`
	Remarks  string `json:"remarks"`
}

func registerSearchRoutes(engine *gin.Engine, deps Deps) {
	group := engine.Group("/api/bf")
	group.GET("/search", func(c *gin.Context) {
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "页码应为 1 或 2")
			return
		}
		result, err := deps.Search.Search(c.Request.Context(), c.Query("q"), page)
		if errors.Is(err, bfsearch.ErrInvalidQuery) {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "请输入 1 至 100 个字符，页码应为 1 或 2")
			return
		}
		if err != nil {
			abortWithError(c, http.StatusBadGateway, CodeSearchUpstream, "暴风资源搜索失败，请重试")
			return
		}
		items := make([]searchItem, len(result.Items))
		for i, r := range result.Items {
			items[i] = searchItem{
				ID: r.ID, Name: r.Name, Picture: r.Picture,
				Year: r.Year, Area: r.Area, Category: r.Category, Remarks: r.Remarks,
			}
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "hasMore": result.HasMore})
	})
	group.GET("/daily", func(c *gin.Context) {
		m, err := deps.Daily.Today(c.Request.Context())
		if err != nil {
			abortWithError(c, http.StatusBadGateway, CodeDailyUpstream, "每日推荐暂时不可用")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"date": m.Date, "title": m.Title, "quote": m.Quote, "rating": m.Rating,
			"year": m.Year, "area": m.Area, "genres": m.Genres,
			"link": m.Link, "image": m.ImageURL,
		})
	})
	group.GET("/search/:id/playlist.m3u", func(c *gin.Context) {
		id := subscriptionID(c)
		if id == 0 {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "资源编号无效")
			return
		}
		data, err := deps.Subscriptions.Preview(c.Request.Context(), id, requestBaseURL(c))
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "audio/x-mpegurl", data)
	})
}
