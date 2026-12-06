package commands

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/cloverworks-hq/rumpty-cli/internal/api"
	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

func TestVMDomainListHTTP(t *testing.T) {
	const domains = `[
		{"uid":"domain-1","vm_uid":"vm-1","vm_app_uid":"vm-1","domain_name":"app.example.com","status":"pending","verification_txt":"app-token","created_at":"2026-12-01T11:00:00Z"},
		{"uid":"domain-2","domain_name":"api.example.com","status":"failed","verification_txt":"api-token","last_error":"DNS record not found","created_at":"2026-12-01T11:00:00Z"},
		{"uid":"domain-3","domain_name":"web.example.com","status":"verified","verification_txt":"web-token","created_at":"2026-12-01T11:00:00Z"}
	]`
	const active = `[{"uid":"domain-4","domain_name":"shop.example.com","status":"active","verification_txt":"shop-token","created_at":"2026-12-01T11:00:00Z"}]`
	for _, tc := range []struct {
		name, data string
		json       bool
		want       []string
		omit       []string
		summary    string
	}{
		{
			name: "table",
			data: domains,
			want: []string{
				"DOMAIN", "STATUS", "TXT NAME", "TXT VALUE", "LAST ERROR",
				"app.example.com", "pending", "rumpty-challenge.app.example.com", "app-token",
				"api.example.com", "failed", "rumpty-challenge.api.example.com", "api-token", "DNS record not found",
				"web.example.com", "verified",
			},
			omit:    []string{"rumpty-challenge.web.example.com", "web-token"},
			summary: "3 domains",
		},
		{
			name:    "single active domain",
			data:    active,
			want:    []string{"shop.example.com", "active"},
			omit:    []string{"rumpty-challenge.shop.example.com", "shop-token"},
			summary: "1 domain",
		},
		{name: "json", data: domains, json: true},
		{name: "empty table", data: "[]", want: []string{"No custom domains for web."}},
		{name: "empty json", data: "null", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateCreds(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "acme", r.Header.Get("X-Workspace-Slug"))
				switch r.URL.Path {
				case "/v1/vms":
					_, _ = io.WriteString(w, `{"success":true,"data":[{"uid":"vm-1","name":"Web One","slug":"web"}]}`)
				case "/v1/vms/vm-1/domains":
					_, _ = io.WriteString(w, `{"success":true,"data":`+tc.data+`}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(server.Close)

			var out, progress bytes.Buffer
			rt := &app.Runtime{
				Config:  &config.Config{},
				Streams: term.Streams{Out: &out, ErrOut: &progress},
			}
			root := NewRoot(rt)
			args := []string{"--api-url", server.URL, "--token", "test-token", "vm", "domain", "ls", "Web One", "--ws", "acme"}
			if tc.json {
				args = append(args, "-o", "json")
			}
			root.SetArgs(args)
			require.NoError(t, root.Execute())
			assert.Empty(t, progress.String())
			if tc.json {
				want := tc.data
				if want == "null" {
					want = "[]"
				}
				assert.JSONEq(t, want, out.String())
			}
			for _, want := range tc.want {
				assert.Contains(t, out.String(), want)
			}
			for _, omit := range tc.omit {
				assert.NotContains(t, out.String(), omit)
			}
			if tc.summary != "" {
				assert.True(t, strings.HasSuffix(out.String(), "\n"+tc.summary+"\n"), "expected count after the table: %q", out.String())
			}
		})
	}
}

func TestVMDomainListAPIError(t *testing.T) {
	isolateCreds(t)
	rt, mock := newRuntime(t, &config.Config{})
	gomock.InOrder(
		mock.EXPECT().ListVMs(gomock.Any(), "acme").Return([]api.VM{{UID: "vm-1", Slug: "web"}}, nil),
		mock.EXPECT().ListVMCustomDomains(gomock.Any(), "acme", "vm-1").Return(nil, assert.AnError),
	)
	var out bytes.Buffer
	rt.Streams.Out = &out
	root := NewRoot(rt)
	root.SetArgs([]string{"--token", "tok", "vm", "domain", "ls", "web", "--ws", "acme"})
	require.ErrorIs(t, root.Execute(), assert.AnError)
	assert.Empty(t, out.String())
}
