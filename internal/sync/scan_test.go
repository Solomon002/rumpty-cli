package sync

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkedDir makes a folder with a nested file and returns it with a symlink to it.
func linkedDir(t *testing.T) (target, link string) {
	t.Helper()
	target = t.TempDir()
	require.NoError(t, writeFile(filepath.Join(target, "a.txt"), "hello"))
	require.NoError(t, writeFile(filepath.Join(target, "nested", "b.txt"), "world!"))
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	return target, link
}

func TestScanLocalSymlinkedRoot(t *testing.T) {
	_, link := linkedDir(t)

	files, err := ScanLocal(link)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, int64(5), files["a.txt"].Size)
	assert.Equal(t, int64(6), files["nested/b.txt"].Size)
}

func TestScanLocalSkipsSymlinksInsideRoot(t *testing.T) {
	target, link := linkedDir(t)
	require.NoError(t, os.Symlink(filepath.Join(target, "a.txt"), filepath.Join(target, "file-link")))
	require.NoError(t, os.Symlink(filepath.Join(target, "nested"), filepath.Join(target, "dir-link")))

	files, err := ScanLocal(link)
	require.NoError(t, err)
	assert.Len(t, files, 2)
}

func TestScanLocalBrokenSymlinkRoot(t *testing.T) {
	target, link := linkedDir(t)
	require.NoError(t, os.RemoveAll(target))

	// An error, not an empty folder, so --delete cannot empty the bucket.
	_, err := ScanLocal(link)
	require.Error(t, err)
}

func TestAddWatchesSymlinkedRoot(t *testing.T) {
	_, link := linkedDir(t)
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()

	require.NoError(t, addWatchesRecursive(watcher, link))
	assert.Len(t, watcher.WatchList(), 2)
}
