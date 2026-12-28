//go:build !linux && !windows

package index

import (
	"context"
	"errors"
)

func platformWatchEvents(ctx context.Context, dir string) (<-chan WatchEvent, error) {
	return nil, errors.New("watch is unsupported on this platform")
}
