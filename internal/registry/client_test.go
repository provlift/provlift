package registry

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/provlift/provlift/internal/model"
)

// withScheme lets the tests drive the client against httptest's HTTP server.
func withScheme(scheme string) Option {
	return func(c *Client) { c.scheme = scheme }
}

type testRegistry struct {
	server    *httptest.Server
	host      string
	authSeen  chan string
	hitCount  *int64
	versions  string
	failTimes *int64
}

func newTestRegistry(t *testing.T, versionsJSON string) *testRegistry {
	t.Helper()

	reg := &testRegistry{
		authSeen:  make(chan string, 16),
		hitCount:  new(int64),
		versions:  versionsJSON,
		failTimes: new(int64),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/terraform.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"providers.v1":"/v1/providers/"}`)
	})
	mux.HandleFunc("/v1/providers/", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(reg.hitCount, 1)
		reg.authSeen <- r.Header.Get("Authorization")

		if remaining := atomic.LoadInt64(reg.failTimes); remaining > 0 {
			atomic.AddInt64(reg.failTimes, -1)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/versions") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if !strings.Contains(r.URL.Path, "/hashicorp/azurerm/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, reg.versions)
	})

	reg.server = httptest.NewServer(mux)
	t.Cleanup(reg.server.Close)
	reg.host = strings.TrimPrefix(reg.server.URL, "http://")
	return reg
}

func (r *testRegistry) client(opts ...Option) *Client {
	base := []Option{withScheme("http"), WithCredentials(NoCredentials{})}
	return New(append(base, opts...)...)
}

func (r *testRegistry) address(t *testing.T, name string) model.Address {
	t.Helper()
	addr, err := model.ParseAddress(r.host + "/" + name)
	if err != nil {
		t.Fatalf("ParseAddress: %v", err)
	}
	return addr
}

const azurermVersions = `{
  "id": "hashicorp/azurerm",
  "versions": [
    {"version": "3.116.0", "protocols": ["5.0"]},
    {"version": "4.0.0", "protocols": ["5.0"]},
    {"version": "3.117.0", "protocols": ["5.0"]},
    {"version": "4.1.0-beta1", "protocols": ["5.0"]},
    {"version": "not-a-version", "protocols": ["5.0"]}
  ]
}`

func TestVersionsDiscoversAndSorts(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	client := reg.client()

	got, err := client.Versions(context.Background(), reg.address(t, "hashicorp/azurerm"))
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}

	var list []string
	for _, v := range got {
		list = append(list, v.Version.String())
	}

	// Unparsable entries are dropped rather than failing the whole lookup, and
	// the result is sorted oldest first.
	want := []string{"3.116.0", "3.117.0", "4.0.0", "4.1.0-beta1"}
	if len(list) != len(want) {
		t.Fatalf("got %v, want %v", list, want)
	}
	for i := range want {
		if list[i] != want[i] {
			t.Fatalf("got %v, want %v", list, want)
		}
	}
}

func TestVersionsAreCached(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	client := reg.client()
	addr := reg.address(t, "hashicorp/azurerm")

	for i := 0; i < 3; i++ {
		if _, err := client.Versions(context.Background(), addr); err != nil {
			t.Fatalf("Versions: %v", err)
		}
	}
	if got := atomic.LoadInt64(reg.hitCount); got != 1 {
		t.Errorf("registry was queried %d times, want 1", got)
	}
}

func TestVersionsUnknownProvider(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	client := reg.client()

	_, err := client.Versions(context.Background(), reg.address(t, "acme/nonexistent"))
	if !errors.Is(err, ErrProviderNotFound) {
		t.Errorf("err = %v, want ErrProviderNotFound", err)
	}
}

func TestVersionsNamesUnreachableRegistry(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	reg.server.Close() // nothing listens on the address any more: connection refused

	client := reg.client()
	_, err := client.Versions(context.Background(), reg.address(t, "hashicorp/azurerm"))
	if err == nil {
		t.Fatal("Versions succeeded against a closed server")
	}
	if want := "cannot reach registry " + reg.host + ": "; !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to contain %q", err, want)
	}
	if strings.Contains(err.Error(), "requesting ") {
		t.Errorf("err = %v, want the cause without Go's request wrapper", err)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Errorf("err = %v, want the network error kept in the chain", err)
	}
}

func TestNetworkCauseIgnoresNonNetworkErrors(t *testing.T) {
	dns := &net.DNSError{Err: "no such host", Name: "tf.invalid-host.example", IsNotFound: true}
	if cause, ok := networkCause(&url.Error{Op: "Get", URL: "https://tf.invalid-host.example", Err: dns}); !ok || !errors.Is(cause, dns) {
		t.Errorf("networkCause(DNS error) = %v, %v; want the DNS error", cause, ok)
	}
	redirect := &url.Error{Op: "Get", URL: "https://x", Err: errors.New("registry redirect changed host or scheme")}
	if _, ok := networkCause(redirect); ok {
		t.Error("a refused redirect is not a network failure")
	}
	if _, ok := networkCause(errors.New("plain")); ok {
		t.Error("an error that is not a *url.Error is not a network failure")
	}
}

func TestVersionsRetriesServerErrors(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	atomic.StoreInt64(reg.failTimes, 1)

	client := reg.client()
	if _, err := client.Versions(context.Background(), reg.address(t, "hashicorp/azurerm")); err != nil {
		t.Fatalf("Versions should have retried past a 500: %v", err)
	}
}

func TestVersionsHonorsRetryAfter(t *testing.T) {
	timestamps := make(chan time.Time, 3)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == discoveryPath {
			fmt.Fprint(w, `{"providers.v1":"/v1/providers/"}`)
			return
		}
		timestamps <- time.Now()
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, azurermVersions)
	}))
	defer server.Close()
	reg := &testRegistry{host: strings.TrimPrefix(server.URL, "http://")}

	if _, err := reg.client().Versions(t.Context(), reg.address(t, "hashicorp/azurerm")); err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("versions requests = %d, want 2", got)
	}
	first, second := <-timestamps, <-timestamps
	if elapsed := second.Sub(first); elapsed < 2*time.Second {
		t.Fatalf("retried after %v, want at least 2s", elapsed)
	}
}

func TestRetryAfterParsesDatesAndCapsDelay(t *testing.T) {
	now := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		header string
		want   time.Duration
	}{
		{"0", 0},
		{"3600", 30 * time.Second},
		{now.Add(8 * time.Second).Format(http.TimeFormat), 8 * time.Second},
		{now.Add(-2 * time.Second).Format(http.TimeFormat), 0},
		{"invalid", -1},
	} {
		if got := retryAfter(tc.header, now); got != tc.want {
			t.Errorf("retryAfter(%q) = %v, want %v", tc.header, got, tc.want)
		}
	}
}

func TestVersionsDoesNotCacheCanceledRetry(t *testing.T) {
	var calls atomic.Int32
	requested := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == discoveryPath {
			fmt.Fprint(w, `{"providers.v1":"/v1/providers/"}`)
			return
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusServiceUnavailable)
			close(requested)
			return
		}
		fmt.Fprint(w, azurermVersions)
	}))
	defer server.Close()
	reg := &testRegistry{host: strings.TrimPrefix(server.URL, "http://")}
	client := reg.client()
	addr := reg.address(t, "hashicorp/azurerm")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := client.Versions(ctx, addr)
		result <- err
	}()
	select {
	case <-requested:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("versions request did not reach the registry")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled lookup returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("lookup did not stop on cancellation")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("canceled lookup made %d requests, want 1", got)
	}
	if _, err := client.Versions(t.Context(), addr); err != nil {
		t.Fatalf("canceled lookup poisoned the cache: %v", err)
	}
}

func TestVersionsSharesConcurrentLookups(t *testing.T) {
	for _, tc := range []struct {
		name         string
		distinct     bool
		wantVersions int32
	}{
		{name: "same provider", wantVersions: 1},
		{name: "different providers on one host", distinct: true, wantVersions: 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var discoveryCalls, versionCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == discoveryPath {
					discoveryCalls.Add(1)
					// Keep discovery in flight while the other clients call Versions.
					time.Sleep(50 * time.Millisecond)
					fmt.Fprint(w, `{"providers.v1":"/v1/providers/"}`)
					return
				}
				versionCalls.Add(1)
				fmt.Fprint(w, azurermVersions)
			}))
			defer server.Close()
			reg := &testRegistry{host: strings.TrimPrefix(server.URL, "http://")}
			client := reg.client()
			start := make(chan struct{})
			results := make(chan error, 6)
			for i := range 6 {
				name := "hashicorp/azurerm"
				if tc.distinct {
					name = fmt.Sprintf("hashicorp/provider%d", i)
				}
				addr := reg.address(t, name)
				go func() {
					<-start
					_, err := client.Versions(t.Context(), addr)
					results <- err
				}()
			}
			close(start)
			for range 6 {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}
			if got := discoveryCalls.Load(); got != 1 {
				t.Errorf("service discovery requests = %d, want 1", got)
			}
			if got := versionCalls.Load(); got != tc.wantVersions {
				t.Errorf("versions requests = %d, want %d", got, tc.wantVersions)
			}
		})
	}
}

func TestVersionsReportsAndCachesDiscoveryNotFound(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()
	reg := &testRegistry{host: strings.TrimPrefix(server.URL, "http://")}
	client := reg.client()

	for _, name := range []string{"hashicorp/azurerm", "hashicorp/random"} {
		_, err := client.Versions(t.Context(), reg.address(t, name))
		if err == nil || errors.Is(err, ErrProviderNotFound) || !strings.Contains(err.Error(), server.URL+discoveryPath) {
			t.Errorf("error = %v, want discovery-specific error naming %s", err, server.URL+discoveryPath)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("service discovery requests = %d, want 1", got)
	}
}

func TestVersionsSendsBearerToken(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	client := reg.client(WithCredentials(StaticCredentials{strings.ToLower(reg.host): "s3cret"}))

	if _, err := client.Versions(context.Background(), reg.address(t, "hashicorp/azurerm")); err != nil {
		t.Fatalf("Versions: %v", err)
	}

	select {
	case got := <-reg.authSeen:
		if got != "Bearer s3cret" {
			t.Errorf("Authorization = %q, want \"Bearer s3cret\"", got)
		}
	default:
		t.Fatal("no request reached the registry")
	}
}

func TestResolveServicePathRejectsSchemeDowngrade(t *testing.T) {
	reg := newTestRegistry(t, azurermVersions)
	client := New()

	if _, err := client.resolveServicePath(reg.host, "https://"+reg.host+"/v1/providers/"); err != nil {
		t.Fatalf("same configured scheme should be accepted: %v", err)
	}
	if _, err := client.resolveServicePath(reg.host, "http://other.example/v1/providers/"); err == nil {
		t.Fatal("expected an HTTP endpoint to be rejected by an HTTPS client")
	}
}

func TestRegistryRejectsCrossHostDiscoveryAndRedirect(t *testing.T) {
	const secret = "registry-secret-never-leak"
	var received atomic.Int64
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			received.Add(1)
		}
		fmt.Fprint(w, azurermVersions)
	}))
	defer attacker.Close()
	for _, redirect := range []bool{false, true} {
		t.Run(fmt.Sprint("redirect=", redirect), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == discoveryPath {
					if redirect {
						fmt.Fprint(w, `{"providers.v1":"/v1/providers/"}`)
					} else {
						fmt.Fprintf(w, `{"providers.v1":%q}`, attacker.URL+"/v1/providers/")
					}
					return
				}
				http.Redirect(w, r, attacker.URL+"/v1/providers/", http.StatusFound)
			}))
			defer server.Close()
			host := strings.TrimPrefix(server.URL, "http://")
			addr, err := model.ParseAddress(host + "/hashicorp/azurerm")
			if err != nil {
				t.Fatal(err)
			}
			client := New(withScheme("http"), WithCredentials(StaticCredentials{host: secret}))
			if _, err := client.Versions(context.Background(), addr); err == nil {
				t.Fatal("expected cross-host endpoint to be rejected")
			}
			if got := received.Load(); got != 0 {
				t.Fatalf("token sent to other host %d times", got)
			}
		})
	}
}

func TestRegistryRejectsOversizedResponse(t *testing.T) {
	reg := newTestRegistry(t, strings.Repeat("x", maxResponseBytes+1))
	_, err := reg.client().Versions(context.Background(), reg.address(t, "hashicorp/azurerm"))
	if err == nil || !strings.Contains(err.Error(), "exceeds 16 MiB") {
		t.Fatalf("oversized response error = %v", err)
	}
}

func TestResolveServicePathRejectsNetworkPathHost(t *testing.T) {
	client := New()
	if _, err := client.resolveServicePath("registry.example", "//attacker.example/v1/providers/"); err == nil {
		t.Fatal("expected a network-path service endpoint to be rejected")
	}
}

func TestEnvVarSuffix(t *testing.T) {
	tests := []struct {
		host string
		want string
	}{
		{"app.terraform.io", "app_terraform_io"},
		{"registry.terraform.io", "registry_terraform_io"},
		{"my-registry.example.com", "my__registry_example_com"},
	}

	for _, tc := range tests {
		if got := EnvVarSuffix(tc.host); got != tc.want {
			t.Errorf("EnvVarSuffix(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestDefaultCredentialsPrefersEnvironment(t *testing.T) {
	t.Setenv("TF_TOKEN_app_terraform_io", "from-env")

	creds := DefaultCredentials()
	got, ok := creds.Token("app.terraform.io")
	if !ok || got != "from-env" {
		t.Errorf("Token() = %q, %v; want \"from-env\", true", got, ok)
	}
}
