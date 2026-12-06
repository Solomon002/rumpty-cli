package commands

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

func runDBQuery(t *testing.T, handler http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	isolateCreds(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	var out bytes.Buffer
	rt := &app.Runtime{
		Config:  &config.Config{},
		Streams: term.Streams{Out: &out, ErrOut: io.Discard},
	}
	root := NewRoot(rt)
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"--api-url", server.URL, "--token", "test-token", "--ws", "acme", "db", "query"}, args...))
	err := root.Execute()
	return out.String(), err
}

func queryServer(t *testing.T, gotBody *map[string]any) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/databases" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":[{"uid":"db-1","name":"Prod","slug":"prod-db","engine":"postgres","status":"ready"}]}`))
		case r.URL.Path == "/v1/databases/db-1/data/query" && r.Method == http.MethodPost:
			assert.Equal(t, "acme", r.Header.Get("X-Workspace-Slug"))
			assert.NoError(t, json.NewDecoder(r.Body).Decode(gotBody))
			_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":{"columns":[{"name":"n","type":"int4"}],"rows":[["7"]],"row_count":1,"truncated":false,"command":"SELECT 1","duration_ms":2}}`))
		default:
			http.NotFound(w, r)
		}
	}
}

func TestDBQuery_printsResult(t *testing.T) {
	var body map[string]any
	out, err := runDBQuery(t, queryServer(t, &body), "prod-db", "SELECT 7 AS n")
	require.NoError(t, err)
	assert.Equal(t, "SELECT 7 AS n", body["sql"])
	assert.InDelta(t, 0, body["db"], 0)
	assert.Regexp(t, `n\s*\n7`, out)
}

func TestDBQuery_redisDBFlagAndJSON(t *testing.T) {
	var body map[string]any
	out, err := runDBQuery(t, queryServer(t, &body), "prod-db", "GET greeting", "--redis-db", "2", "-o", "json")
	require.NoError(t, err)
	assert.InDelta(t, 2, body["db"], 0)
	assert.Contains(t, out, `"row_count": 1`)
}

func TestDBQuery_usageErrors(t *testing.T) {
	var body map[string]any
	for name, args := range map[string][]string{
		"no arguments":     {},
		"only a database":  {"prod-db"},
		"too many":         {"prod-db", "SELECT 1", "extra"},
		"redis db too big": {"prod-db", "PING", "--redis-db", "16"},
		"bad output":       {"prod-db", "SELECT 1", "-o", "yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runDBQuery(t, queryServer(t, &body), args...)
			require.Error(t, err)
		})
	}
	assert.Nil(t, body, "no query may be sent for a usage error")
}
