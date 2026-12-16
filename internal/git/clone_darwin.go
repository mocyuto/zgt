//go:build darwin

package git

import "golang.org/x/sys/unix"

// cloneFile creates dst as a copy-on-write clone of src (APFS).
// dst が既存の場合や別ボリュームの場合はエラー。
func cloneFile(src, dst string) error {
	return unix.Clonefile(src, dst, 0)
}
