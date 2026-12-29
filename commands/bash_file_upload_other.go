//go:build !darwin && !linux

package commands

import (
	"errors"
	"time"
)

func ExecuteBashFileUpload(*Context, []string, time.Duration) error {
	return errors.New("Bash file upload requires a Unix executor")
}

func ExecuteBashFileDownload(*Context, []string, time.Duration) error {
	return errors.New("Bash file download requires a Unix executor")
}
