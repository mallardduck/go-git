//go:build !js

package git

import (
	"os"

	"github.com/go-git/go-billy/v6/osfs"
)

// reusableRootFS returns a worktree filesystem to use for a single bulk
// checkout/reset. When the worktree lives on an OS-backed billy filesystem,
// it opens one *os.Root for the whole operation and wraps it in the same
// validating worktreeFilesystem, so each file is opened relative to a
// reused directory instead of opening and closing a fresh root per call.
// It falls back to the default filesystem when that is not possible. Either
// way the returned filesystem caches the leading directories it validates,
// so it must only be used by the one operation.
func (w *Worktree) reusableRootFS() (*worktreeFilesystem, func()) {
	bos, ok := w.filesystem.Filesystem.(*osfs.BoundOS)
	if !ok {
		return w.filesystem.withDirCache(), func() {}
	}
	root, err := os.OpenRoot(bos.Root())
	if err != nil {
		return w.filesystem.withDirCache(), func() {}
	}
	rfs, err := osfs.FromRoot(root)
	if err != nil {
		_ = root.Close()
		return w.filesystem.withDirCache(), func() {}
	}
	fs := newWorktreeFilesystem(rfs, w.filesystem.protectNTFS, w.filesystem.protectHFS).withDirCache()
	// Every RootOS call goes through the os.Root, whose OpenFile honours
	// O_EXCL as open(2) does.
	fs.exclusiveCreate = true
	return fs, func() { _ = root.Close() }
}
