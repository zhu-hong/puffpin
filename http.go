package main

import (
	"crypto/tls"
	"log"
	"net/http"
	"strconv"

	"local/puffpin/api"
	"local/puffpin/internal/platform/localnet"
	"local/puffpin/internal/repo/localcert"
	"local/puffpin/internal/server"
)

func newHTTPServer(web http.Handler, svc services) *server.Server {
	authority, err := localcert.LoadOrCreate(httpsCertDir())
	if err != nil {
		log.Fatalf("failed to prepare the local CA: %v", err)
	}
	certificates, err := server.NewRotatingCertificate(authority, localnet.TLSHosts)
	if err != nil {
		log.Fatalf("failed to prepare the HTTPS certificate: %v", err)
	}
	handler := api.NewRouter(web, api.Deps{
		LineSpeed:     svc.lineSpeed,
		AdBlock:       svc.adBlock,
		Subscriptions: svc.subscriptions,
		Chat:          svc.chat,
		ChatFiles:     svc.chatFiles,
		Trackpad:      svc.trackpad,
		LANHost:       localnet.IPv4,
		HTTPSPort:     listenPort,
		CACertPEM:     authority.CACertPEM(),
	})
	return server.NewTLS(":"+strconv.Itoa(listenPort), handler, &tls.Config{
		// GetCertificate 在本地网络地址变化时重签证书，不用重启。
		GetCertificate: certificates.GetCertificate,
		MinVersion:     tls.VersionTLS12,
	})
}
