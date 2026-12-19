//go:build !darwin

package core

import "context"

func convertAVIFToPNG(_ context.Context, _ []byte) ([]byte, bool) {
	return nil, false
}
