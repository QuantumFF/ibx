//go:build !ibxtestreadings

package helper

import "time"

func lostAfter() time.Duration {
	return 2 * time.Minute
}
