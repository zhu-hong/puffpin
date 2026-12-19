package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// corsMiddleware 只给可信页面回显 CORS 头：Wails 窗口（wails:// 或
// wails.localhost）、本机开发页，以及与请求同源的本机页面。任意来源在
// 路由之前就会被拒绝，写请求的预检也不会通过。
//
// 它挂在 engine 上而不是 /api 分组，预检在 gin 方法路由之前就答完，
// 不会被 HandleMethodNotAllowed 变成 405。
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if !originAllowed(c.Request) {
				abortWithError(c, http.StatusForbidden, CodeForbiddenOrigin, "origin not allowed")
				return
			}
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
