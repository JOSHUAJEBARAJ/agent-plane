package main

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type UserRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

func NewUserRateLimiter() *UserRateLimiter {
	return &UserRateLimiter{
		limiters: make(map[string]*rate.Limiter),
	}
}

func (r *UserRateLimiter) GetLimiter(userID string) *rate.Limiter {
	r.mu.Lock()
	defer r.mu.Unlock()

	limiter, exists := r.limiters[userID]

	if !exists {
		limiter = rate.NewLimiter(
			rate.Every(6*time.Second),
			5,
		)

		r.limiters[userID] = limiter
	}

	return limiter
}
