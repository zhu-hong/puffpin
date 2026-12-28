package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"strconv"

	"local/puffpin/api"
	"local/puffpin/internal/platform/localnet"
	"local/puffpin/internal/repo/localcert"
	"local/puffpin/internal/server"
)

type httpsConfig struct {
	caPEM        []byte
	certificates *server.RotatingCertificate
}

func prepareHTTPS() (httpsConfig, error) {
	dir, err := httpsCertDir()
	if err != nil {
		return httpsConfig{}, err
	}
	authority, err := localcert.LoadOrCreate(dir)
	if err != nil {
		return httpsConfig{}, fmt.Errorf("准备本地 CA 失败：%w", err)
	}
	certificates, err := server.NewRotatingCertificate(authority, localnet.TLSHosts)
	if err != nil {
		return httpsConfig{}, fmt.Errorf("准备 HTTPS 证书失败：%w", err)
	}
	return httpsConfig{caPEM: authority.CACertPEM(), certificates: certificates}, nil
}

func newHTTPServer(web http.Handler, svc services, https httpsConfig) *server.Server {
	handler := api.NewRouter(web, api.Deps{
		Closing:       svc.closing,
		AdBlock:       svc.adBlock,
		Subscriptions: svc.subscriptions,
		Search:        svc.search,
		Daily:         svc.daily,
		Chat:          svc.chat,
		ChatFiles:     svc.chatFiles,
		Trackpad:      svc.trackpad,
		LANHost:       localnet.IPv4,
		HTTPSPort:     listenPort,
		CACertPEM:     https.caPEM,
	})
	return server.NewTLS(":"+strconv.Itoa(listenPort), handler, &tls.Config{
		// GetCertificate 在本地网络地址变化时重签证书，不用重启。
		GetCertificate: https.certificates.GetCertificate,
		MinVersion:     tls.VersionTLS12,
	})
}
