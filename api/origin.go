package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// hostAllowed 判断 Host 头能否属于本机服务。浏览器按 URL 写 Host：
// 回环、wails.localhost 和任何 IP 字面量都算本机可达的地址；
// DNS rebinding 的页面带的是攻击者域名，不满足这条规则。
func hostAllowed(host string) bool {
	name := hostnameOf(host)
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	return net.ParseIP(lower) != nil
}

// originAllowed 判断请求的 Origin 是否来自可信页面：Wails 窗口、本机开发页、
// 回环地址，或者和请求 Host 同源的本机页面（手机局域网打开的那个页面）。
// 没有 Origin 头的请求不是浏览器跨源请求，交给 Host 校验兜底。
func originAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Scheme, "wails") {
		return true
	}
	host := parsed.Hostname()
	if host == "" {
		return false
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

// hostnameOf 去掉 Host 或 Host:port 里的端口与 IPv6 方括号。
func hostnameOf(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return strings.Trim(name, "[]")
	}
	return strings.Trim(host, "[]")
}

// hostGuardMiddleware 拒绝 Host 不属于本机地址的请求。它和来源校验一起
// 挡住 DNS rebinding：攻击者域名解析到 127.0.0.1 时，Host 仍是攻击者的域名。
func hostGuardMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !hostAllowed(c.Request.Host) {
			abortWithError(c, http.StatusForbidden, CodeForbiddenHost, "host not allowed")
			return
		}
		c.Next()
	}
}
