package service

import (
	"fmt"

	"local/puffpin/internal/platform/filedialog"
	"local/puffpin/internal/usecase/subscription"
)

// SubscriptionService 只在桌面提供原生保存，播放地址和文件内容由本机生成。
type SubscriptionService struct {
	subscriptions *subscription.Service
	baseURL       string
	prompt        func(string) (string, error)
}

func NewSubscription(subscriptions *subscription.Service, baseURL string, prompt func(string) (string, error)) *SubscriptionService {
	return &SubscriptionService{subscriptions: subscriptions, baseURL: baseURL, prompt: prompt}
}

func (s *SubscriptionService) SaveSubscription(id int) error {
	content, name, err := s.subscriptions.Export(id, s.baseURL)
	if err != nil {
		return fmt.Errorf("导出订阅失败：%w", err)
	}
	return filedialog.SavePlaylist(func() (string, error) { return s.prompt(name) }, content)
}
