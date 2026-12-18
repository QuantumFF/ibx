//go:build ibxtestreadings

package helper

import (
	"os"
	"time"
)

func lostAfter() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("IBX_TEST_LOST_AFTER")); err == nil && d > 0 {
		return d
	}
	return 2 * time.Minute
}
