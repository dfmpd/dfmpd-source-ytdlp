//go:build !linux

package ytdlp

import (
	"context"
	"errors"
)

func run(context.Context, string, []string, int) ([]byte, error) {
	return nil, errors.New("extractor process ownership currently requires Linux")
}
