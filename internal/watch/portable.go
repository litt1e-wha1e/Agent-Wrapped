//go:build !windows && !linux && (!darwin || !cgo)

package watch

import (
	"context"
	"errors"
)

const native = false

// A portable fallback until each platform has its own event source.
func listen(context.Context, target, func(), *queue) error {
	return errors.New("native notifications unavailable")
}
