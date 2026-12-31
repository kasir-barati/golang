package llm_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/kasir-barati/golang/internal/llm"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestFaker(t *testing.T) {
	t.Run("should reply within the latency bounds", func(t *testing.T) {
		// synctest runs on a fake clock, so nothing actually sleeps.
		synctest.Test(t, func(t *testing.T) {
			faker := llm.NewFaker(2*time.Second, 0)

			for range 100 {
				start := time.Now()

				reply, err := faker.Reply(t.Context(), "hi")

				require.NoError(t, err)
				assert.NotEmpty(t, reply)
				assert.GreaterOrEqual(t, time.Since(start), llm.MinLatency)
				assert.Less(t, time.Since(start), 2*time.Second)
			}
		})
	})

	t.Run("should always fail at a failure rate of 1", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, err := llm.NewFaker(llm.MinLatency, 1).Reply(t.Context(), "hi")

			assert.ErrorIs(t, err, llm.ErrUnavailable)
		})
	})

	t.Run("should stop when the context is cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := llm.NewFaker(time.Minute, 0).Reply(ctx, "hi")

		assert.ErrorIs(t, err, context.Canceled)
	})
}
