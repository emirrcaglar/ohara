//go:build windows

package lanlibrary

import (
	"context"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// WatchFolders listens for file/folder additions, removals, renames, and writes
// inside the given directories (recursively) and invokes onChange when anything changes.
func WatchFolders(ctx context.Context, folders []string, onChange func()) {
	const notifyFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME |
		windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE |
		windows.FILE_NOTIFY_CHANGE_LAST_WRITE

	stopEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(stopEvent)

	handles := []windows.Handle{stopEvent}
	for _, folder := range folders {
		abs, err := filepath.Abs(folder)
		if err != nil {
			continue
		}
		h, err := windows.FindFirstChangeNotification(abs, true, notifyFilter)
		if err != nil || h == windows.InvalidHandle {
			continue
		}
		handles = append(handles, h)
	}
	defer func() {
		for _, h := range handles[1:] {
			_ = windows.FindCloseChangeNotification(h)
		}
	}()
	if len(handles) == 1 {
		return
	}

	go func() {
		<-ctx.Done()
		_ = windows.SetEvent(stopEvent)
	}()

	for {
		event, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		if err != nil || ctx.Err() != nil {
			return
		}
		idx := int(event - windows.WAIT_OBJECT_0)
		if idx <= 0 || idx >= len(handles) {
			return
		}
		if onChange != nil {
			onChange()
		}
		if err := windows.FindNextChangeNotification(handles[idx]); err != nil {
			return
		}
	}
}
