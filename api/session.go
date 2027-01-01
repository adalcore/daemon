package api

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Session struct {
	deadline time.Time
	done     chan struct{}
	once     sync.Once
	result   error
	attempts int
}

func NewSession(deadline time.Time, attempts int) *Session {
	return &Session{
		deadline: deadline,
		attempts: attempts,
		done:     make(chan struct{}),
	}
}

func (s *Session) resolve(err error) error {
	s.once.Do(func() {
		if err == nil && !time.Now().Before(s.deadline) {
			err = context.DeadlineExceeded
		}

		s.result = err
		close(s.done)
	})

	return s.result
}

func (s *Session) Acknowledge() error {
	return s.resolve(nil)
}

func (s *Session) Reject(err error) error {
	return s.resolve(err)
}

func (s *Session) Attempt() error {
	if s.attempts <= 0 {
		return fmt.Errorf("Cannot decrement an attempt from a session with no attempts left")
	}
	s.attempts--
	return nil
}

func (s *Session) Wait(ctx context.Context) error {
	ctx, cancel := context.WithDeadline(ctx, s.deadline)
	defer cancel()

	select {
	case <-s.done:
		return s.result
	case <-ctx.Done():
		return s.resolve(ctx.Err())
	}
}
