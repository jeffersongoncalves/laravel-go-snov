// Package snov is a Snov.io API client for Laravel for Go: domain search,
// email finder and verifier, prospects, lists, technology checker and drip
// campaigns.
//
// Every call carries an OAuth client-credentials bearer token, minted once and
// cached until shortly before it expires.
package snov

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

// Object is a JSON object.
type Object = map[string]any

// Config holds the package settings, read from SNOV_* env vars.
type Config struct {
	ClientID     string // SNOV_CLIENT_ID
	ClientSecret string // SNOV_CLIENT_SECRET
	BaseURL      string // SNOV_BASE_URL, default https://api.snov.io/v1
}

// ErrNotConfigured is returned when the client id or secret is missing.
var ErrNotConfigured = errors.New("snov: client id and secret are not configured")

// APIError is a non-2xx answer.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("snov.io API error (%d): %s", e.Status, e.Message)
}

// Snov is the package and the client.
type Snov struct {
	configure []func(cfg *Config)
	config    Config

	// ponytail: per-process token cache; move to the cache store if processes must share it.
	mu      sync.Mutex
	token   string
	expires time.Time
}

// New returns the package. Configure functions run after the env is read.
func New(configure ...func(cfg *Config)) *Snov {
	return &Snov{configure: configure}
}

// WithConfig returns a client for cfg, without the package's env reading.
func WithConfig(cfg Config) *Snov {
	return &Snov{config: cfg}
}

// Register reads SNOV_* and installs the client.
func (s *Snov) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		ClientID:     env.String("SNOV_CLIENT_ID", ""),
		ClientSecret: env.String("SNOV_CLIENT_SECRET", ""),
		BaseURL:      env.String("SNOV_BASE_URL", ""),
	}
	for _, configure := range s.configure {
		configure(&cfg)
	}
	s.config = cfg
	app.Services(s)
	return nil
}

// From returns the Snov installed on ctx's application.
func From(ctx context.Context) *Snov {
	return laravel.ServicesOf[*Snov](ctx)
}

func (s *Snov) baseURL() string {
	if s.config.BaseURL == "" {
		return "https://api.snov.io/v1"
	}
	return strings.TrimRight(s.config.BaseURL, "/")
}

// AccessToken returns the OAuth token, minted once and cached.
func (s *Snov) AccessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Now().Before(s.expires) {
		return s.token, nil
	}
	if s.config.ClientID == "" || s.config.ClientSecret == "" {
		return "", ErrNotConfigured
	}
	client := httpclient.BaseURL(s.baseURL()).AcceptJSON().JSON(Object{
		"grant_type": "client_credentials", "client_id": s.config.ClientID, "client_secret": s.config.ClientSecret,
	})
	body, err := send(ctx, client, "POST", "/oauth/access_token")
	if err != nil {
		return "", err
	}
	data, _ := body.(Object)
	token, _ := data["access_token"].(string)
	if token == "" {
		return "", &APIError{Status: 200, Message: errorMessage(body, "Snov.io returned no access token.")}
	}
	lifetime := 3600
	switch v := data["expires_in"].(type) {
	case float64:
		lifetime = int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			lifetime = n
		}
	}
	s.token, s.expires = token, time.Now().Add(time.Duration(max(lifetime-60, 60))*time.Second)
	return token, nil
}

func send(ctx context.Context, client *httpclient.Client, method, uri string) (any, error) {
	res, err := client.Send(ctx, method, uri)
	if err != nil {
		return nil, err
	}
	var body any
	_ = json.Unmarshal(res.Body, &body)
	if res.Failed() {
		return nil, &APIError{Status: res.Status, Message: errorMessage(body, res.Text())}
	}
	if body == nil {
		body = Object{}
	}
	return body, nil
}

func errorMessage(body any, fallback string) string {
	object, _ := body.(Object)
	for _, key := range []string{"message", "error_description", "error"} {
		if message, ok := object[key].(string); ok {
			return message
		}
	}
	return fallback
}

func (s *Snov) call(ctx context.Context, method, uri string, query url.Values, body any) (any, error) {
	token, err := s.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	client := httpclient.BaseURL(s.baseURL()).AcceptJSON().Token(token)
	if len(query) > 0 {
		client = client.Query(query)
	}
	if body != nil {
		client = client.JSON(body)
	}
	return send(ctx, client, method, uri)
}

// Get sends a GET with query parameters. The result is the decoded JSON
// (usually an Object, an array for list endpoints).
func (s *Snov) Get(ctx context.Context, uri string, query url.Values) (any, error) {
	return s.call(ctx, "GET", uri, query, nil)
}

// Post sends a POST with a JSON body.
func (s *Snov) Post(ctx context.Context, uri string, body any) (any, error) {
	return s.call(ctx, "POST", uri, nil, body)
}

// compact leaves out empty optional fields.
func compact(body Object) Object {
	for key, value := range body {
		if value == "" {
			delete(body, key)
		}
	}
	return body
}

// Domains is the domain search.
func (s *Snov) Domains() Domains { return Domains{s} }

// Emails is the email finder and verifier.
func (s *Snov) Emails() Emails { return Emails{s} }

// Prospects are the prospect profiles.
func (s *Snov) Prospects() Prospects { return Prospects{s} }

// Lists are the prospect lists.
func (s *Snov) Lists() Lists { return Lists{s} }

// Campaigns are the drip campaigns.
func (s *Snov) Campaigns() Campaigns { return Campaigns{s} }

// Technology runs the technology checker for domain.
func (s *Snov) Technology(ctx context.Context, domain string) (any, error) {
	return s.Post(ctx, "/get-technology-checker", Object{"domain": domain})
}

type Domains struct{ s *Snov }

// Search lists a domain's emails. kind: all, personal or generic. Page with lastID.
func (d Domains) Search(ctx context.Context, domain, kind string, limit, lastID int) (any, error) {
	return d.s.Post(ctx, "/get-domain-emails-with-info", Object{"domain": domain, "type": kind, "limit": limit, "lastId": lastID})
}
func (d Domains) Count(ctx context.Context, domain string) (any, error) {
	return d.s.Post(ctx, "/get-domain-emails-count", Object{"domain": domain})
}

type Emails struct{ s *Snov }

func (e Emails) Find(ctx context.Context, firstName, lastName, domain string) (any, error) {
	return e.s.Post(ctx, "/get-emails-from-names", Object{"firstName": firstName, "lastName": lastName, "domain": domain})
}
func (e Emails) Verify(ctx context.Context, emails ...string) (any, error) {
	return e.s.Post(ctx, "/get-emails-verification-status", Object{"emails": emails})
}

type Prospects struct{ s *Snov }

func (p Prospects) Find(ctx context.Context, email string) (any, error) {
	return p.s.Post(ctx, "/get-prospect-by-email", Object{"email": email})
}

// AddToList adds a prospect; empty names or list id are left out.
func (p Prospects) AddToList(ctx context.Context, email, firstName, lastName, listID string) (any, error) {
	return p.s.Post(ctx, "/add-prospect-to-list", compact(Object{"email": email, "firstName": firstName, "lastName": lastName, "listId": listID}))
}

type Lists struct{ s *Snov }

func (l Lists) All(ctx context.Context) (any, error) {
	return l.s.Get(ctx, "/get-user-lists", nil)
}
func (l Lists) Prospects(ctx context.Context, listID string, page, perPage int) (any, error) {
	return l.s.Post(ctx, "/prospect-list", Object{"listId": listID, "page": page, "perPage": perPage})
}

type Campaigns struct{ s *Snov }

func (c Campaigns) All(ctx context.Context) (any, error) {
	return c.s.Get(ctx, "/get-user-campaigns", nil)
}
func (c Campaigns) Emails(ctx context.Context, campaignID string) (any, error) {
	return c.s.Get(ctx, "/get-emails-from-campaign", url.Values{"id": {campaignID}})
}
func (c Campaigns) AddProspect(ctx context.Context, campaignID, email, firstName, lastName string) (any, error) {
	return c.s.Post(ctx, "/add-prospect-to-email-campaign", compact(Object{"campaignId": campaignID, "email": email, "firstName": firstName, "lastName": lastName}))
}
