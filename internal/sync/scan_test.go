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

func TestAddWatchesForRootSymlinkedRoot(t *testing.T) {
	_, link := linkedDir(t)
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()

	require.NoError(t, addWatchesForRoot(watcher, link))
	assert.Len(t, watcher.WatchList(), 2)
}

func TestAddWatchesForRootBrokenSymlink(t *testing.T) {
	target, link := linkedDir(t)
	require.NoError(t, os.RemoveAll(target))
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()

	require.Error(t, addWatchesForRoot(watcher, link))
}

// A folder that appears inside the synced one is added with
// addWatchesRecursive; a symlink there must not pull in its target.
func TestAddWatchesRecursiveSkipsSymlinks(t *testing.T) {
	target, _ := linkedDir(t)
	outside, _ := linkedDir(t) // a separate folder with a nested folder
	require.NoError(t, os.Symlink(outside, filepath.Join(target, "dir-link")))
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()

	require.NoError(t, addWatchesRecursive(watcher, target))
	assert.ElementsMatch(t, []string{target, filepath.Join(target, "nested")}, watcher.WatchList())

	// Called on the link itself, as for a link that just appeared, it adds nothing.
	other, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer other.Close()
	require.NoError(t, addWatchesRecursive(other, filepath.Join(target, "dir-link")))
	assert.Empty(t, other.WatchList())
}
