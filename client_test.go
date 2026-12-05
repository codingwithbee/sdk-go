package bee

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewClientDefaults(t *testing.T) {
	client := NewClient()
	if client.mode != backendCLI {
		t.Fatalf("default mode = %v, want CLI", client.mode)
	}
	if client.cliCommand != DefaultCLICommand {
		t.Fatalf("default command = %q, want %q", client.cliCommand, DefaultCLICommand)
	}
	if client.apiBaseURL != DefaultAPIBaseURL {
		t.Fatalf("default base URL = %q, want %q", client.apiBaseURL, DefaultAPIBaseURL)
	}
	if client.currentTransport() == nil {
		t.Fatal("default transport is nil")
	}
}

func TestUseCliAndUseApiChain(t *testing.T) {
	client := NewClient()
	if got := client.UseCli(""); got != client {
		t.Fatal("UseCli did not return the receiver")
	}
	if client.cliCommand != DefaultCLICommand {
		t.Fatalf("empty command = %q, want default", client.cliCommand)
	}
	if got := client.UseApi(""); got != client {
		t.Fatal("UseApi did not return the receiver")
	}
	if client.apiBaseURL != DefaultAPIBaseURL {
		t.Fatalf("empty base URL = %q, want default", client.apiBaseURL)
	}
	if _, ok := client.currentTransport().(*apiTransport); !ok {
		t.Fatalf("transport = %T, want *apiTransport", client.currentTransport())
	}
}

func TestSwitchingBackendResetsTransport(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '{"tools":["cli-tool"]}'; fi`)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tools":["api-tool"]}`))
	}))
	defer server.Close()

	client := NewClient(WithCLI(command))
	first := client.currentTransport()
	tools, err := client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("CLI ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0] != "cli-tool" {
		t.Fatalf("CLI tools = %v", tools)
	}

	client.UseApi(server.URL)
	if client.currentTransport() == first {
		t.Fatal("switching to the API did not reset the transport")
	}
	tools, err = client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("API ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0] != "api-tool" {
		t.Fatalf("API tools = %v", tools)
	}
	if requests != 1 {
		t.Fatalf("API requests = %d, want 1", requests)
	}

	client.UseCli(command)
	if _, ok := client.currentTransport().(*cliTransport); !ok {
		t.Fatalf("transport = %T, want *cliTransport", client.currentTransport())
	}
}

func TestOptionsLastBackendWins(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '{"tools":[]}'; fi`)
	client := NewClient(WithAPI("http://127.0.0.1:9"), WithCLI(command))
	if client.mode != backendCLI {
		t.Fatalf("mode = %v, want CLI", client.mode)
	}
	if _, err := client.ListTools(context.Background()); err != nil {
		t.Fatalf("ListTools: %v", err)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := map[string]string{
		"":                          DefaultAPIBaseURL,
		"  ":                        DefaultAPIBaseURL,
		"http://example.com/":       "http://example.com",
		"http://example.com/v1///":  "http://example.com/v1",
		"http://127.0.0.1:8787/v1":  "http://127.0.0.1:8787/v1",
		"http://example.com/api/v1": "http://example.com/api/v1",
	}
	for input, want := range tests {
		if got := normalizeBaseURL(input); got != want {
			t.Errorf("normalizeBaseURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestVersionedURL(t *testing.T) {
	tests := []struct {
		base string
		path string
		want string
	}{
		{"http://127.0.0.1:8787", "/tools", "http://127.0.0.1:8787/v1/tools"},
		{"http://127.0.0.1:8787/", "/tools", "http://127.0.0.1:8787/v1/tools"},
		{"http://127.0.0.1:8787/v1", "/tools", "http://127.0.0.1:8787/v1/tools"},
		{"http://example.com/api", "tools", "http://example.com/api/v1/tools"},
	}
	for _, test := range tests {
		transport := newAPITransport(test.base, nil)
		if got := transport.versionedURL(test.path); got != test.want {
			t.Errorf("versionedURL(%q, %q) = %q, want %q", test.base, test.path, got, test.want)
		}
	}
}

func TestNilContextIsAccepted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tools":["read"]}`))
	}))
	defer server.Close()

	client := NewClient(WithAPI(server.URL))
	tools, err := client.ListTools(nil) //nolint:staticcheck // nil context is deliberately tolerated
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0] != "read" {
		t.Fatalf("tools = %v", tools)
	}
}

func TestWithHTTPClient(t *testing.T) {
	used := false
	base := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		used = true
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"tools":["read"]}`)),
			Request:    request,
		}, nil
	})}
	client := NewClient(WithAPI("http://example.com"), WithHTTPClient(base))
	if _, err := client.ListTools(context.Background()); err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if !used {
		t.Fatal("custom HTTP client was not used")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestZeroValueClient(t *testing.T) {
	command, _ := newFakeCLI(t, `if [ "$1" = "--list-tools" ]; then echo '{"tools":["read"]}'; fi`)
	t.Setenv("PATH", filepath.Dir(command)+":"+os.Getenv("PATH"))

	var client Client
	tools, err := client.ListTools(context.Background())
	if err != nil {
		t.Fatalf("zero-value ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0] != "read" {
		t.Fatalf("tools = %v", tools)
	}
}
