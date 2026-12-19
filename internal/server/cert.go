package server

import (
	"crypto/tls"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// CertificateIssuer 为给定的主机列表复用或重签服务器证书。
// localcert.Authority 满足这个接口。
type CertificateIssuer interface {
	ServerCertificate(hosts []string) (tls.Certificate, error)
}

const (
	// certificateRecheckInterval 限制检查网络地址变化的频率。换网后最多这么久
	// 就会重签一张覆盖新 IP 的证书，而不用重启。
	certificateRecheckInterval = 5 * time.Second
	// certificateRenewCheckInterval 限制没有换网时向签发器询问证书是否到期的
	// 频率。证书在到期前 30 天就会重签，每小时问一次足够。
	certificateRenewCheckInterval = time.Hour
)

// RotatingCertificate 是 tls.Config.GetCertificate 的回调：主机列表在
// 服务运行期间变化（例如笔记本换 WiFi）时，用当前 CA 重签服务器证书。
type RotatingCertificate struct {
	issuer CertificateIssuer
	hosts  func() []string
	now    func() time.Time

	mu          sync.Mutex
	certificate *tls.Certificate
	hostsKey    string
	checkedAt   time.Time
	renewedAt   time.Time

	// refreshMu 让同一时间只有一个握手进入刷新。拿不到锁的握手直接用
	// 缓存证书，不在网卡枚举和磁盘 I/O 上排队。
	refreshMu sync.Mutex
}

// NewRotatingCertificate 先加载一次证书，确保启动阶段就能暴露签发错误。
func NewRotatingCertificate(issuer CertificateIssuer, hosts func() []string) (*RotatingCertificate, error) {
	r := &RotatingCertificate{issuer: issuer, hosts: hosts, now: time.Now}
	hostList := hosts()
	certificate, err := issuer.ServerCertificate(hostList)
	if err != nil {
		return nil, err
	}
	r.certificate = &certificate
	r.hostsKey = strings.Join(hostList, ",")
	r.checkedAt = r.now()
	r.renewedAt = r.checkedAt
	return r, nil
}

// GetCertificate 提供给 tls.Config。certificateRecheckInterval 内直接复用
// 内存里的证书，不枚举网卡；窗口到期后枚举一次网卡，只有主机列表变化或到了
// certificateRenewCheckInterval 才调用签发器。
func (r *RotatingCertificate) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	now := r.now()
	r.mu.Lock()
	certificate := r.certificate
	due := certificate == nil || !now.Before(r.checkedAt.Add(certificateRecheckInterval))
	r.mu.Unlock()
	if !due {
		return certificate, nil
	}

	if !r.refreshMu.TryLock() {
		r.mu.Lock()
		certificate = r.certificate
		r.mu.Unlock()
		if certificate != nil {
			return certificate, nil
		}
		// 没有可用的旧证书时只能等这次刷新结束。
		r.refreshMu.Lock()
	}
	defer r.refreshMu.Unlock()

	// 等锁期间可能已有别的握手完成了刷新，再看一眼时间。
	now = r.now()
	r.mu.Lock()
	certificate = r.certificate
	if certificate != nil && now.Before(r.checkedAt.Add(certificateRecheckInterval)) {
		r.mu.Unlock()
		return certificate, nil
	}
	r.mu.Unlock()

	hostList := r.hosts()
	key := strings.Join(hostList, ",")

	r.mu.Lock()
	certificate = r.certificate
	hostsChanged := key != r.hostsKey
	renewDue := !now.Before(r.renewedAt.Add(certificateRenewCheckInterval))
	r.mu.Unlock()

	if !hostsChanged && !renewDue {
		r.mu.Lock()
		r.checkedAt = now
		r.mu.Unlock()
		return certificate, nil
	}

	next, err := r.issuer.ServerCertificate(hostList)
	if err != nil {
		// 旧证书还能用时继续服务，下一次握手再试；启动阶段失败已在 New 返回。
		r.mu.Lock()
		certificate = r.certificate
		if certificate != nil {
			r.checkedAt = now
			if !hostsChanged {
				r.renewedAt = now
			}
		}
		r.mu.Unlock()
		if certificate != nil {
			slog.Warn("refresh HTTPS certificate failed; keeping the previous certificate", "err", err)
			return certificate, nil
		}
		return nil, err
	}
	r.mu.Lock()
	r.certificate = &next
	r.hostsKey = key
	r.checkedAt = now
	r.renewedAt = now
	r.mu.Unlock()
	return &next, nil
}
