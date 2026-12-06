package commands

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

func runDBResize(t *testing.T, handler http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	isolateCreds(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	var out bytes.Buffer
	rt := &app.Runtime{
		Config:  &config.Config{},
		Streams: term.Streams{Out: &out, ErrOut: &out},
	}
	root := NewRoot(rt)
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"--api-url", server.URL, "--token", "test-token", "--ws", "acme", "db", "resize"}, args...))
	err := root.Execute()
	return out.String(), err
}

func resizeServer(t *testing.T, resizeBody *map[string]any, resizes *int) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/databases" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":[{"uid":"db-1","name":"Prod","slug":"prod-db","engine":"postgres","status":"ready","plan_slug":"database-playground-lag-1","zone_slug":"lag-1","storage_gib":1}]}`))
		case r.URL.Path == "/v1/databases/plans":
			_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":[` +
				`{"name":"Playground","slug":"database-playground-lag-1","engine":"postgres","zone_slug":"lag-1","vcpu":1,"memory_mib":256,"included_disk_gib":1,"available":true},` +
				`{"name":"Seed","slug":"database-seed-lag-1","engine":"postgres","zone_slug":"lag-1","vcpu":1,"memory_mib":512,"included_disk_gib":5,"monthly_price_cents":200,"currency":"USD","available":true}]}`))
		case r.URL.Path == "/v1/databases/db-1/resize" && r.Method == http.MethodPost:
			*resizes++
			assert.Equal(t, "acme", r.Header.Get("X-Workspace-Slug"))
			assert.NoError(t, json.NewDecoder(r.Body).Decode(resizeBody))
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"success":true,"message":"queued","data":{"operation_id":"op-1","database":{"uid":"db-1"},"status":"queued"}}`))
		case r.URL.Path == "/v1/operations/op-1":
			_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":{"uid":"op-1","status":"succeeded"}}`))
		default:
			http.NotFound(w, r)
		}
	}
}

func TestDBResize_withYesResizes(t *testing.T) {
	var body map[string]any
	resizes := 0
	out, err := runDBResize(t, resizeServer(t, &body, &resizes), "prod-db", "--plan", "Seed", "--yes")
	require.NoError(t, err)
	assert.Equal(t, 1, resizes)
	assert.Equal(t, "database-seed-lag-1", body["plan_slug"])
	assert.Contains(t, out, "Resized prod-db to Seed")
}

func TestDBResize_withoutYesAndWithoutTerminalRefuses(t *testing.T) {
	var body map[string]any
	resizes := 0
	_, err := runDBResize(t, resizeServer(t, &body, &resizes), "prod-db", "--plan", "Seed")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--yes")
	assert.Zero(t, resizes, "nothing may be resized without confirmation")
}

func TestDBResize_usageErrors(t *testing.T) {
	var body map[string]any
	resizes := 0
	for name, args := range map[string][]string{
		"no arguments": {},
		"missing plan": {"prod-db", "--yes"},
		"too many":     {"prod-db", "extra", "--plan", "Seed", "--yes"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runDBResize(t, resizeServer(t, &body, &resizes), args...)
			require.Error(t, err)
		})
	}
	assert.Zero(t, resizes)
}
