package subscriptions

import model "local/puffpin/internal/domain/subscription"

// List 只用于存储测试，在同一把锁下检查顺序和分集内容。
func (s *Store) List() ([]model.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshLocked(); err != nil {
		return nil, err
	}
	out := make([]model.Subscription, len(s.subs))
	for i, sub := range s.subs {
		out[i] = clone(sub)
	}
	return out, nil
}
