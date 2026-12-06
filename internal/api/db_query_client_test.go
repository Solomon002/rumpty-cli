package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloverworks-hq/rumpty-cli/internal/api"
)

func TestClient_RunDatabaseQuery(t *testing.T) {
	t.Parallel()

	var workspace string
	var body map[string]any
	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/databases/db-uid-1/data/query", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		workspace = r.Header.Get("X-Workspace-Slug")
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		writeJSON(t, w, http.StatusOK, apiEnvelope(true, "ok", "", map[string]any{
			"columns":     []map[string]any{{"name": "id", "type": "int8"}, {"name": "note", "type": "text"}},
			"rows":        [][]any{{"12650", "paid"}, {"12649", nil}},
			"row_count":   2,
			"truncated":   true,
			"command":     "SELECT 2",
			"duration_ms": 4,
		}))
	}))

	got, err := api.NewClient(srv.URL, "tok").RunDatabaseQuery(context.Background(), "production-team", "db-uid-1", "SELECT id, note FROM orders", 3)
	require.NoError(t, err)
	assert.Equal(t, "production-team", workspace)
	assert.Equal(t, "SELECT id, note FROM orders", body["sql"])
	assert.InDelta(t, 3, body["db"], 0)
	require.Len(t, got.Columns, 2)
	assert.Equal(t, "int8", got.Columns[0].Type)
	require.Len(t, got.Rows, 2)
	assert.Equal(t, "12650", *got.Rows[0][0])
	assert.Nil(t, got.Rows[1][1])
	assert.Equal(t, 2, got.RowCount)
	assert.True(t, got.Truncated)
	assert.Equal(t, "SELECT 2", got.Command)
	assert.Equal(t, 4, got.DurationMS)
}

func TestClient_RunDatabaseQuery_missingColumnsAndRowsAreEmpty(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, http.StatusOK, apiEnvelope(true, "ok", "", map[string]any{"row_count": 0, "truncated": false, "duration_ms": 1}))
	}))

	got, err := api.NewClient(srv.URL, "tok").RunDatabaseQuery(context.Background(), "production-team", "db-uid-1", "SET x", 0)
	require.NoError(t, err)
	assert.NotNil(t, got.Columns)
	assert.NotNil(t, got.Rows)
}

func TestClient_RunDatabaseQuery_readOnlyErrorShowsServerMessage(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, http.StatusBadRequest, apiEnvelope(false, "the data viewer is read-only: DELETE is not allowed", "", nil))
	}))

	_, err := api.NewClient(srv.URL, "tok").RunDatabaseQuery(context.Background(), "production-team", "db-uid-1", "DELETE FROM orders", 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the data viewer is read-only")
}
