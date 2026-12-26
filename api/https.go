package api

import (
	"net"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

const httpsCAPath = "/api/https/ca.crt"

type httpsInfoDTO struct {
	URL   string `json:"url"`
	CAURL string `json:"caUrl"`
}

// registerHTTPSRoutes 暴露 HTTPS 入口信息和 CA 证书下载；两者在 HTTP 和
// HTTPS 入口都能访问，设备信任 CA 之前要先从 HTTP 页面下载它。
func registerHTTPSRoutes(engine *gin.Engine, deps Deps) {
	api := engine.Group("/api")
	api.GET("/https", httpsInfo(deps))
	api.GET("/https/ca.crt", downloadCACertificate(deps))
}

func httpsInfo(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		url := ""
		if deps.LANHost != nil {
			if host, ok := deps.LANHost(); ok && host != "" {
				url = "https://" + net.JoinHostPort(host, strconv.Itoa(deps.HTTPSPort))
			}
		}
		c.JSON(http.StatusOK, httpsInfoDTO{URL: url, CAURL: httpsCAPath})
	}
}

func downloadCACertificate(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Disposition", `attachment; filename="puffpin-ca.crt"`)
		c.Data(http.StatusOK, "application/x-x509-ca-cert", deps.CACertPEM)
	}
}
