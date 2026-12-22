package common

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestRepositoryFailureCodes(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		code   string
	}{
		{"missing", http.StatusNotFound, inventory.MetadataNotFound},
		{"authentication", http.StatusUnauthorized, inventory.MetadataAuthentication},
		{"forbidden", http.StatusForbidden, inventory.MetadataAuthentication},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(test.status) }))
			defer server.Close()
			ctx, failures := WithRepositoryFailures(context.Background())
			if DownloadUrlFromRepos(ctx, server.Client(), "artifact.pom", nil, RepoConfig{Url: server.URL}) {
				t.Fatal("failed metadata request succeeded")
			}
			if !slices.Equal(failures.Codes(), []string{test.code}) {
				t.Fatalf("codes = %v", failures.Codes())
			}
		})
	}
	t.Run("invalid_pom", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "invalid") }))
		defer server.Close()
		ctx, failures := WithRepositoryFailures(context.Background())
		if DownloadUrlFromRepos(ctx, server.Client(), "artifact.pom", func(RepoConfig, io.Reader) error { return inventory.ErrInvalidMetadata }, RepoConfig{Url: server.URL}) {
			t.Fatal("invalid metadata succeeded")
		}
		if !slices.Equal(failures.Codes(), []string{inventory.MetadataInvalid}) {
			t.Fatalf("codes = %v", failures.Codes())
		}
	})
}
