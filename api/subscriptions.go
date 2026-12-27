package api

import (
	"errors"
	"fmt"
	model "local/puffpin/internal/domain/subscription"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"local/puffpin/internal/usecase/subscription"
)

type createSubscriptionRequest struct {
	URL string `json:"url"`
}

type reorderSubscriptionsRequest struct {
	IDs []int `json:"ids"`
}

type subscriptionDTO struct {
	ID                int        `json:"id"`
	Name              string     `json:"name"`
	Cover             string     `json:"cover"`
	EpisodeCount      int        `json:"episodeCount"`
	SyncedAt          time.Time  `json:"syncedAt"`
	UpdateAvailableAt *time.Time `json:"updateAvailableAt"`
}
type saveResponse struct {
	Path string `json:"path"`
}

// registerSubscriptionRoutes mounts the detail-page subscriptions. The routes
// are under /api/bf because they feed the same ad-filtered playlist.
func registerSubscriptionRoutes(engine *gin.Engine, deps Deps) {
	api := engine.Group("/api")
	api.GET("/bf/subscriptions", listSubscriptions(deps))
	api.POST("/bf/subscriptions", createSubscription(deps))
	api.POST("/bf/subscriptions/check", syncSubscriptions(deps, false))
	api.POST("/bf/subscriptions/refresh", syncSubscriptions(deps, true))
	api.PUT("/bf/subscriptions/order", reorderSubscriptions(deps))
	api.DELETE("/bf/subscriptions/:id", deleteSubscription(deps))
	api.POST("/bf/subscriptions/:id/refresh", refreshSubscription(deps))
	api.POST("/bf/subscriptions/:id/save", saveSubscription(deps))
	api.GET("/bf/subscriptions/:id/playlist.m3u", serveSubscriptionPlaylist(deps))
}

func syncSubscriptions(deps Deps, refresh bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := deps.Subscriptions.SyncPending(c.Request.Context(), refresh); err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func listSubscriptions(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		subs, err := deps.Subscriptions.List()
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		out := make([]subscriptionDTO, 0, len(subs))
		for _, sub := range subs {
			out = append(out, newSubscriptionDTO(sub))
		}
		c.JSON(http.StatusOK, out)
	}
}

func createSubscription(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		limitJSONBody(c)
		var request createSubscriptionRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "request body must be a JSON object")
			return
		}
		sub, err := deps.Subscriptions.Add(c.Request.Context(), request.URL)
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.JSON(http.StatusCreated, newSubscriptionDTO(sub.Summary()))
	}
}

func reorderSubscriptions(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		limitJSONBody(c)
		var request reorderSubscriptionsRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			abortWithError(c, http.StatusBadRequest, CodeBadRequest, "request body must be a JSON object")
			return
		}
		if err := deps.Subscriptions.Reorder(request.IDs); err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func deleteSubscription(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := deps.Subscriptions.Delete(subscriptionID(c)); err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func refreshSubscription(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sub, err := deps.Subscriptions.Refresh(c.Request.Context(), subscriptionID(c))
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.JSON(http.StatusOK, newSubscriptionDTO(sub.Summary()))
	}
}

func saveSubscription(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		path, _, err := deps.Subscriptions.Download(subscriptionID(c), requestBaseURL(c))
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		c.JSON(http.StatusOK, saveResponse{Path: path})
	}
}

func serveSubscriptionPlaylist(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		content, filename, err := deps.Subscriptions.Export(subscriptionID(c), requestBaseURL(c))
		if err != nil {
			abortWithSubscriptionError(c, err)
			return
		}
		// inline=1 给播放器用：同一份 m3u，不带 attachment，避免被当成下载文件。
		if c.Query("inline") != "1" {
			c.Header("Content-Disposition", fmt.Sprintf(
				`attachment; filename="subscription.m3u"; filename*=UTF-8''%s`,
				url.PathEscape(filename),
			))
		}
		c.Data(http.StatusOK, "audio/x-mpegurl", content)
	}
}

func newSubscriptionDTO(sub model.Summary) subscriptionDTO {
	return subscriptionDTO{ID: sub.ID, Name: sub.Resource.Name, Cover: sub.Resource.Cover, EpisodeCount: sub.EpisodeCount, SyncedAt: sub.SyncedAt, UpdateAvailableAt: sub.UpdateAvailableAt()}
}
func subscriptionID(c *gin.Context) int {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// abortWithSubscriptionError maps usecase errors to the protocol's stable
// codes, without leaking storage or filesystem details.
func abortWithSubscriptionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, subscription.ErrBadURL):
		abortWithError(c, http.StatusBadRequest, CodeSubscriptionBadURL, "请输入暴风资源详情页链接")
	case errors.Is(err, subscription.ErrDuplicate):
		abortWithError(c, http.StatusConflict, CodeSubscriptionDuplicate, "这个页面已经订阅过了")
	case errors.Is(err, subscription.ErrNotFound):
		abortWithError(c, http.StatusNotFound, CodeSubscriptionNotFound, "订阅不存在")
	case errors.Is(err, subscription.ErrUpstream):
		abortWithError(c, http.StatusBadGateway, CodeSubscriptionUpstream, "暴风资源接口请求失败，请稍后重试")
	case errors.Is(err, subscription.ErrInvalidPage):
		abortWithError(c, http.StatusUnprocessableEntity, CodeSubscriptionInvalidPage, "未获取到有效的暴风资源信息，请稍后重试")
	case errors.Is(err, subscription.ErrSaveFailed):
		abortWithError(c, http.StatusInternalServerError, CodeSubscriptionSaveFailed, "保存文件失败")
	case errors.Is(err, subscription.ErrBadOrder):
		abortWithError(c, http.StatusBadRequest, CodeBadRequest, "订阅顺序已变化，请刷新后重试")
	default:
		abortWithError(c, http.StatusInternalServerError, CodeInternal, "订阅数据读写失败，请检查本机订阅文件后重启")
	}
}
