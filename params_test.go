package slog

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Params(t *testing.T) {
	t.Run("Params is empty by default", func(t *testing.T) {
		emptyParams := Params(context.Background())
		require.NotNil(t, emptyParams)
		require.Empty(t, emptyParams)
	})

	t.Run("Params does not panic on nil context", func(t *testing.T) {
		assert.Empty(t, Params(nil))
	})

	t.Run("Params returns a map that can be mutated", func(t *testing.T) {
		ctx := WithParams(context.Background(), map[string]string{"key": "value"})

		heldParams := Params(ctx)
		heldParams["key"] = "new_value"

		// The original context should not be affected by our mutation
		assert.Equal(t, map[string]string{"key": "value"}, Params(ctx))
	})
}

func Test_WithParams(t *testing.T) {
	t.Run("single use of WithParams", func(t *testing.T) {
		// WithParams returns a new context containing the params
		ctx1 := context.Background()
		ctx2 := WithParams(ctx1, map[string]string{"key": "value"})
		assert.Empty(t, ctx1)
		assert.Equal(t, map[string]string{"key": "value"}, Params(ctx2))
	})

	t.Run("multiple calls to WithParams", func(t *testing.T) {
		ctx1 := context.Background()
		ctx2 := WithParams(ctx1, map[string]string{"key1": "value1"})
		ctx3 := WithParams(ctx2, map[string]string{"key2": "value2"})
		assert.Empty(t, ctx1)
		assert.Equal(t, map[string]string{"key1": "value1"}, Params(ctx2))
		assert.Equal(t, map[string]string{"key1": "value1", "key2": "value2"}, Params(ctx3))
	})

	t.Run("later values take precedence", func(t *testing.T) {
		ctx1 := context.Background()
		ctx2 := WithParams(ctx1, map[string]string{"key": "value1"})
		ctx3 := WithParams(ctx2, map[string]string{"key": "value2"})
		assert.Empty(t, ctx1)
		assert.Equal(t, map[string]string{"key": "value1"}, Params(ctx2))
		assert.Equal(t, map[string]string{"key": "value2"}, Params(ctx3))
	})

	t.Run("Supports custom ~string types", func(t *testing.T) {
		type customEnum string

		const (
			val1 customEnum = "val1"
			val2 customEnum = "val2"
		)

		ctx1 := context.Background()
		ctx2 := WithParams(ctx1, map[customEnum]customEnum{val1: val2})
		ctx3 := WithParam(ctx1, val1, val2)
		assert.Empty(t, ctx1)
		assert.Equal(t, map[string]string{"val1": "val2"}, Params(ctx2))
		assert.Equal(t, map[string]string{"val1": "val2"}, Params(ctx3))
	})

	t.Run("repeated calls replace the params layer", func(t *testing.T) {
		base := context.WithValue(context.Background(), testKey{}, "value")
		ctx := base
		for i := 0; i < 3; i++ {
			ctx = WithParam(ctx, "item_id", strconv.Itoa(i))
		}

		paramsCtx, ok := ctx.(*slogParamsContext)
		require.True(t, ok)
		assert.Equal(t, base, paramsCtx.Context)
		assert.Equal(t, map[string]string{"item_id": "2"}, Params(ctx))
		assert.Equal(t, "value", ctx.Value(testKey{}))
	})

	t.Run("values set between calls are kept", func(t *testing.T) {
		ctx1 := WithParam(context.Background(), "key1", "value1")
		ctx2 := context.WithValue(ctx1, testKey{}, "value")
		ctx3 := WithParam(ctx2, "key2", "value2")
		assert.Equal(t, map[string]string{"key1": "value1"}, Params(ctx1))
		assert.Equal(t, map[string]string{"key1": "value1", "key2": "value2"}, Params(ctx3))
		assert.Equal(t, "value", ctx3.Value(testKey{}))
	})

	t.Run("cancellation and deadlines pass through", func(t *testing.T) {
		deadline := time.Now().Add(time.Hour)
		parent, cancel := context.WithDeadline(context.Background(), deadline)
		ctx := WithParam(WithParam(parent, "key1", "value1"), "key2", "value2")
		child, cancelChild := context.WithCancel(ctx)
		defer cancelChild()

		gotDeadline, ok := ctx.Deadline()
		require.True(t, ok)
		assert.Equal(t, deadline, gotDeadline)

		cancel()
		select {
		case <-child.Done():
		case <-time.After(time.Second):
			t.Fatal("child context wasn't cancelled with its parent")
		}
		assert.Equal(t, context.Canceled, ctx.Err())
		assert.Equal(t, context.Canceled, child.Err())
	})

	t.Run("a nil parent works like context.Background", func(t *testing.T) {
		var nilCtx context.Context
		ctx := WithParam(nilCtx, "key", "value")
		assert.Equal(t, map[string]string{"key": "value"}, Params(ctx))
		assert.Nil(t, ctx.Done())
		assert.NoError(t, ctx.Err())
	})
}

type testKey struct{}

func Benchmark_WithParams(b *testing.B) {
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		_ = WithParams(ctx, map[string]string{
			"k1": "v1",
			"k2": "v2",
			"k3": "v3",
		})
	}
}

func Benchmark_WithParam(b *testing.B) {
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		ctx := WithParam(ctx, "k1", "v1")
		ctx = WithParam(ctx, "k2", "v2")
		_ = WithParam(ctx, "k3", "v3")
	}
}

func Benchmark_Params_Uncached(b *testing.B) {
	contexts := make([]context.Context, b.N)
	for i := 0; i < b.N; i++ {
		ctx := context.Background()
		ctx = WithParam(ctx, "k1", "v1")
		ctx = WithParam(ctx, "k2", "v2")
		ctx = WithParam(ctx, "k3", "v3")
		contexts[i] = ctx
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = Params(contexts[i])
	}
}

func Benchmark_Params_Cached(b *testing.B) {
	ctx := context.Background()
	ctx = WithParam(ctx, "k1", "v1")
	ctx = WithParam(ctx, "k2", "v2")
	ctx = WithParam(ctx, "k3", "v3")
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = Params(ctx)
	}
}

func Benchmark_WithParamInLoop(b *testing.B) {
	base := context.WithValue(context.Background(), testKey{}, "value")
	for i := 0; i < b.N; i++ {
		ctx := base
		for j := 0; j < 500; j++ {
			ctx = WithParam(ctx, "item_id", "item")
			_ = ctx.Value(testKey{})
		}
	}
}
