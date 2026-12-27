package linespeed

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"time"

	"local/puffpin/internal/domain/bfzy"
)

type Store interface {
	Load() (bfzy.SpeedReport, error)
	Save(bfzy.SpeedReport) error
}

type batch struct {
	started time.Time
	results map[int]bfzy.LineResult
}

func (s *Service) Latest() (bfzy.SpeedReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Load()
}

// 只合并服务端实测的结果，客户端不能提交耗时、排名或时间。
func (s *Service) RunLine(ctx context.Context, run string, id int) (bfzy.LineResult, error) {
	elapsed, err := s.Measure(ctx, id)
	if errors.Is(err, ErrInvalidLine) {
		return bfzy.LineResult{}, err
	}
	if ctx.Err() != nil {
		return bfzy.LineResult{}, ctx.Err()
	}
	result := bfzy.LineResult{ID: id, Milliseconds: elapsed.Round(time.Millisecond).Milliseconds()}
	if err != nil {
		log.Printf("线路 %d 测速失败: %v", id, err)
		result.Failure = lineFailure(err)
	}
	if run == "" {
		return result, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return bfzy.LineResult{}, ctx.Err()
	}
	now := time.Now().UTC()
	for key, b := range s.runs {
		if now.Sub(b.started) > 5*time.Minute {
			delete(s.runs, key)
		}
	}
	b := s.runs[run]
	if b == nil {
		if len(s.runs) >= 128 {
			return bfzy.LineResult{}, errors.New("未完成的测速轮次过多")
		}
		b = &batch{started: now, results: make(map[int]bfzy.LineResult)}
		s.runs[run] = b
	}
	b.results[id] = result
	if len(b.results) < bfzy.LineCount {
		return result, nil
	}
	delete(s.runs, run)
	report := bfzy.SpeedReport{MeasuredAt: now, Ranked: make([]bfzy.LineResult, 0, bfzy.LineCount)}
	for _, r := range b.results {
		report.Ranked = append(report.Ranked, r)
	}
	report.Rank()
	return result, s.store.Save(report)
}

func lineFailure(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "连接超时"
	case errors.As(err, &dns):
		return "解析失败"
	case errors.As(err, &cert):
		return "证书错误"
	case errors.Is(err, bfzy.ErrLineDenied):
		return "访问受限"
	case errors.Is(err, bfzy.ErrLinePage):
		return "页面异常"
	case errors.Is(err, bfzy.ErrLineRedirect):
		return "跳转异常"
	default:
		return "连接失败"
	}
}
