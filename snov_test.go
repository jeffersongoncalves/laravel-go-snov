package snov_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	snov "github.com/jeffersongoncalves/laravel-go-snov"
)

func cfg() snov.Config {
	return snov.Config{ClientID: "id", ClientSecret: "secret"}
}

func newApp(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{snov.New()}}, with...)
}

func TestMintsOneTokenAndSignsCalls(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).
		Respond("*/oauth/access_token", httpclienttest.JSON(map[string]any{"access_token": "tok", "expires_in": 3600})).
		Respond("*", httpclienttest.JSON(map[string]any{"success": true}))
	s := snov.WithConfig(cfg())

	if _, err := s.Emails().Verify(client.Context(), "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Prospects().AddToList(client.Context(), "ada@example.com", "Ada", "", "7"); err != nil {
		t.Fatal(err)
	}

	tokens := 0
	for _, req := range fake.Sent() {
		if strings.HasSuffix(req.URL, "/oauth/access_token") {
			tokens++
		}
		if strings.HasSuffix(req.URL, "/add-prospect-to-list") {
			if !req.HasHeader("Authorization", "Bearer tok") {
				t.Error("missing bearer token")
			}
			var body map[string]any
			_ = json.Unmarshal(req.Body, &body)
			if len(body) != 3 || body["firstName"] != "Ada" || body["listId"] != "7" {
				t.Errorf("body = %v (empty lastName must be left out)", body)
			}
		}
	}
	if tokens != 1 {
		t.Errorf("token minted %d times, want 1", tokens)
	}
}

func TestMissingCredentialsAndAPIErrors(t *testing.T) {
	client := newApp(t)
	if _, err := snov.WithConfig(snov.Config{}).Lists().All(client.Context()); !errors.Is(err, snov.ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}

	httpclienttest.New(client).Respond("*", httpclienttest.JSON(map[string]any{"error": "invalid_client"}).WithStatus(401))
	var apiErr *snov.APIError
	_, err := snov.WithConfig(cfg()).Lists().All(client.Context())
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || apiErr.Message != "invalid_client" {
		t.Errorf("err = %v", err)
	}
}

func TestPackageReadsTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{
		"SNOV_BASE_URL": "http://snov.test/v1", "SNOV_CLIENT_ID": "id", "SNOV_CLIENT_SECRET": "secret",
	}))
	fake := httpclienttest.New(client).Respond("*", httpclienttest.JSON(map[string]any{"access_token": "t"}))

	_, _ = snov.From(client.Context()).Technology(client.Context(), "example.com")
	fake.AssertSent(func(req *httpclienttest.Request) bool { return strings.HasPrefix(req.URL, "http://snov.test/v1/") })
}
