// Package llm stands in for a large language model.
package llm

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

// MinLatency is the shortest a call takes.
const MinLatency = 500 * time.Millisecond

const fakeReply = "This is a fake reply."

// ErrUnavailable is a simulated failure of the model.
var ErrUnavailable = errors.New("llm is unavailable")

// Faker is slow and fails like a real model, as configured.
type Faker struct {
	maxLatency  time.Duration
	failureRate float64
}

// NewFaker returns a Faker whose calls take between MinLatency and maxLatency
// and fail with a probability of failureRate (0 to 1).
func NewFaker(maxLatency time.Duration, failureRate float64) *Faker {
	return &Faker{maxLatency: maxLatency, failureRate: failureRate}
}

// Reply answers message after a random delay.
func (f *Faker) Reply(ctx context.Context, _ string) (string, error) {
	latency := MinLatency
	if spread := f.maxLatency - MinLatency; spread > 0 {
		latency += rand.N(spread) //nolint:gosec // not security sensitive
	}

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(latency):
	}

	if rand.Float64() < f.failureRate { //nolint:gosec // not security sensitive
		return "", ErrUnavailable
	}

	return fakeReply, nil
}
