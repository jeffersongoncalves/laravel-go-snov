![Laravel Go Snov](banners/laravel-go-snov.png)

# Laravel Go Snov

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-snov?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-snov/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-snov/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-snov/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-snov?style=flat-square)](LICENSE.md)

[Snov.io](https://snov.io) API client for [Laravel for Go](https://laravel.com/go): domain search, email finder and verifier, prospects, lists, technology checker and drip campaigns. Built on the framework's HTTP client, so `httpclienttest` fakes work in your tests.

Go port of [jeffersongoncalves/laravel-snov](https://github.com/jeffersongoncalves/laravel-snov).

> Laravel for Go is in beta (0.x). This package follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-snov
```

```go
import snov "github.com/jeffersongoncalves/laravel-go-snov"

laravel.Options{
	Packages: []laravel.Package{snov.New()},
}
```

## Configuration

| Env | Default |
|---|---|
| `SNOV_CLIENT_ID` | — |
| `SNOV_CLIENT_SECRET` | — |
| `SNOV_BASE_URL` | `https://api.snov.io/v1` |

The OAuth access token is minted on the first call and cached in memory until 60 seconds before it expires.

## Usage

```go
func leads(r *web.Request) *web.Response {
	s := snov.From(r)

	s.Domains().Search(r, "acme.com", "all", 100, 0)
	s.Domains().Count(r, "acme.com")
	s.Emails().Find(r, "Ada", "Lovelace", "acme.com")
	s.Emails().Verify(r, "ada@acme.com", "bob@acme.com")
	s.Prospects().Find(r, "ada@acme.com")
	s.Prospects().AddToList(r, "ada@acme.com", "Ada", "", "123") // empty fields are left out
	s.Lists().All(r)
	s.Technology(r, "acme.com")
	s.Campaigns().AddProspect(r, "42", "ada@acme.com", "", "")

	// Anything else
	s.Post(r, "/get-balance", snov.Object{})
	// ...
}
```

Every call returns the decoded JSON (`any`: usually a `snov.Object`, an array for list endpoints). Errors: `snov.ErrNotConfigured`, `*snov.APIError{Status, Message}` (non-2xx), or the HTTP client's own errors. The PHP package returned `null` instead.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
