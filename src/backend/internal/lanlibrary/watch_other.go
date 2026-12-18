//go:build !windows

package lanlibrary

import "context"

// WatchFolders is a no-op on non-Windows platforms, which rely on the periodic rescan ticker.
func WatchFolders(context.Context, []string, func()) {}
