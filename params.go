package slog

import (
	"context"
	"testing"

	"github.com/benbjohnson/immutable"
)

// WithParams returns a copy of the parent context containing the given log parameters.
// Any log events generated using the returned context will include these parameters
// as metadata.
//
// For example:
//
//	 ctx := slog.WithParams(ctx, map[string]string{
//	   "foo_id": fooID,
//	   "bar_id": barID,
//	 })
//
//	slog.Info(ctx, "Linking foo to bar")  // includes foo_id and bar_id parameters
//
// If the parent context already contains parameters set by a previous call to WithParams,
// the new parameters will be merged with the existing set, with newer values taking
// precedence over older ones.
//
// We copy the contents of the map into an internal structure here, so while it
// is safe to modify the map after being passed in, any changes won't be visible
// to successive slog calls.
//
// Calling WithParams or WithParam on a context that WithParams returned replaces that context's params layer rather
// than adding another, so repeated calls don't slow down lookups on the returned context.
func WithParams[K ~string, V ~string](parent context.Context, input map[K]V) context.Context {
	if parent == nil {
		parent = context.Background()
	}

	base := parent
	var p params
	if parentParams, ok := parent.(*slogParamsContext); ok {
		// The new layer already holds the parent's params, so skip the parent's layer
		base = parentParams.Context
		p = parentParams.node.mergedParams
	} else if node := paramNodeFromContext(parent); node != nil {
		p = node.mergedParams
	} else {
		p = immutable.NewMap[string, string](nil)
	}

	for k, v := range input {
		p = p.Set(string(k), string(v))
	}
	return &slogParamsContext{
		Context: base,
		node:    &paramNode{mergedParams: p},
	}
}

// WithParam is shorthand for calling WithParams with a single key-value pair.
func WithParam[K ~string, V ~string](ctx context.Context, key K, value V) context.Context {
	return WithParams(ctx, map[K]V{key: value})
}

// Params returns all parameters stored in the given context using WithParams. This
// function is intended to be used by libraries _other_ than slog that want access to the
// set of parameters (e.g. `monzo/terrors` functions).
//
// The return value is guaranteed to be non-nil and can be safely mutated by the caller.
func Params(ctx context.Context) map[string]string {
	paramNode := paramNodeFromContext(ctx)
	if paramNode == nil {
		return map[string]string{}
	}
	// As above, we return a copy to allow safe mutation
	return paramsToBuiltinMap(paramNode.mergedParams)
}

func paramsToBuiltinMap(p params) map[string]string {
	m := map[string]string{}

	it := p.Iterator()
	for !it.Done() {
		k, v, _ := it.Next()
		m[k] = v
	}
	return m
}

type params = *immutable.Map[string, string]

type paramNode struct {
	mergedParams params
}

type contextKeyParamNode struct{}

// slogParamsContext is used instead of context.WithValue so that WithParams can see the context below a params layer.
type slogParamsContext struct {
	context.Context
	node *paramNode
}

func (c *slogParamsContext) Value(key any) any {
	if _, ok := key.(contextKeyParamNode); ok {
		return c.node
	}
	return c.Context.Value(key)
}

func paramNodeFromContext(ctx context.Context) *paramNode {
	if ctx == nil {
		return nil
	}

	stackAny := ctx.Value(contextKeyParamNode{})
	if stackAny == nil {
		return nil
	}

	stack, ok := stackAny.(*paramNode)
	if !ok {
		// This should never happen, and would typically indicate a bug in this library.
		// If it happens in a test case we panic to ensure the failure isn't silently
		// occurring in unit tests, otherwise we just log loudly.
		errMsg := "internal error: slog.paramNodeFromContext: context value is not a *paramNode"
		if testing.Testing() {
			panic(errMsg)
		} else {
			Critical(context.Background(), errMsg)
			return nil
		}
	}

	return stack
}
