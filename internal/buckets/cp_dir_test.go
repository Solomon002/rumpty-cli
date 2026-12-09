package buckets_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/cloverworks-hq/rumpty-cli/internal/api"
	"github.com/cloverworks-hq/rumpty-cli/internal/api/mocks"
	"github.com/cloverworks-hq/rumpty-cli/internal/buckets"
)

// download runs `bucket cp assets/reports/2026/report.pdf <dest>` against a
// server that serves "pdf bytes".
func download(t *testing.T, dest string) error {
	t.Helper()
	return downloadKey(t, "reports/2026/report.pdf", dest)
}

// downloadKey is download for an object stored under the given key.
func downloadKey(t *testing.T, key, dest string) error {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pdf bytes"))
	}))
	t.Cleanup(srv.Close)

	obj := testObject()
	obj.Key = key
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListAssetBuckets(gomock.Any(), "prod-team").Return([]api.AssetBucket{testBucket()}, nil)
	mock.EXPECT().ListBucketObjects(gomock.Any(), "prod-team", "bkt-1").Return([]api.AssetObject{obj}, nil)
	mock.EXPECT().CreateObjectReadURL(gomock.Any(), "prod-team", "obj-1").
		Return(api.ObjectReadURLResult{ReadURL: srv.URL}, nil).AnyTimes()
	rt, _ := newObjectsRuntime(t, mock)

	return buckets.Cp(context.Background(), rt, "assets/"+key, dest)
}

func assertDownloaded(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "pdf bytes", string(data))
}

func TestCp_downloadsToFilePath(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "mine.pdf")

	require.NoError(t, download(t, dest))
	assertDownloaded(t, dest)
}

func TestCp_downloadsIntoExistingFolder(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, download(t, dir))
	assertDownloaded(t, filepath.Join(dir, "report.pdf"))
}

func TestCp_downloadsIntoCurrentFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	require.NoError(t, download(t, "."))
	assertDownloaded(t, filepath.Join(dir, "report.pdf"))
}

func TestCp_downloadsIntoNewFolderWithTrailingSlash(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "downloads") + string(filepath.Separator)

	require.NoError(t, download(t, dest))
	assertDownloaded(t, filepath.Join(dir, "downloads", "report.pdf"))
}

func TestCp_refusesKeyNameWithBackslashIntoFolder(t *testing.T) {
	dir := t.TempDir()

	err := downloadKey(t, `reports/a\..\..\evil.exe`, dir)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "safe file name")
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries, "nothing should be written")
}

func TestCp_backslashKeyIsFineWhenYouNameTheFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "mine.exe")

	require.NoError(t, downloadKey(t, `reports/a\..\..\evil.exe`, dest))
	assertDownloaded(t, dest)
}
