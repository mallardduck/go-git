package git

import (
	"bytes"
	"io"
	"runtime"
	"testing"

	"github.com/go-git/go-billy/v6/osfs"
	"github.com/stretchr/testify/require"

	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
)

// streamObject is a blob whose reader, like a pack's decompressor, has no
// WriteTo, so a copy from it goes through a buffer.
type streamObject struct{ *plumbing.MemoryObject }

func (o streamObject) Reader() (io.ReadCloser, error) {
	r, err := o.MemoryObject.Reader()
	return struct{ io.ReadCloser }{r}, err
}

// TestCheckoutCopiesThroughPooledBuffer checks that writing a blob to a
// worktree file goes through go-git's pooled buffer. Billy's OS files embed
// *os.File, whose ReadFrom io.CopyBuffer would otherwise call, and which
// falls back to io.Copy, and a new 32KiB buffer per file, for a source it
// cannot splice, such as a pack's decompressor.
func TestCheckoutCopiesThroughPooledBuffer(t *testing.T) { //nolint:paralleltest // reads process-wide MemStats
	content := bytes.Repeat([]byte("x"), 100<<10)
	fs := osfs.New(t.TempDir())
	w := &Worktree{filesystem: newWorktreeFilesystem(fs, false, false)}
	cfg := config.NewConfig()

	mo := &plumbing.MemoryObject{}
	mo.SetType(plumbing.BlobObject)
	_, err := mo.Write(content)
	require.NoError(t, err)
	blob, err := object.DecodeBlob(streamObject{mo})
	require.NoError(t, err)
	f := object.NewFile("checkout", filemode.Regular, blob)

	const runs = 20
	var total uint64
	for range runs {
		dst, err := fs.Create("checkout")
		require.NoError(t, err)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		require.NoError(t, w.copyObjectToWorktree(cfg, f, dst))
		runtime.ReadMemStats(&after)
		require.NoError(t, dst.Close())
		total += after.TotalAlloc - before.TotalAlloc
	}
	require.Less(t, total/runs, uint64(8<<10), "bytes allocated writing a blob to a worktree file")
}
