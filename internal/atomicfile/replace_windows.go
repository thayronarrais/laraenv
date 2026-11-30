//go:build windows

package atomicfile

import (
	"time"

	"golang.org/x/sys/windows"
)

func replace(source, target string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	// A short-lived reader of an existing destination can make MoveFileEx
	// return either error. Keep the same fully written temporary file and
	// preserve the native error if the destination stays locked.
	for delay := 5 * time.Millisecond; ; delay *= 2 {
		err = windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if err != windows.ERROR_ACCESS_DENIED && err != windows.ERROR_SHARING_VIOLATION {
			return err
		}
		if delay > 80*time.Millisecond {
			return err
		}
		time.Sleep(delay)
	}
}
