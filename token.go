package alfakit

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
)

// TokenLifetime is how long a page's context token is accepted. Older tokens are refused
// with a 419, which the client answers with a reload.
const TokenLifetime = 24 * time.Hour

// PageContext is what every page carries, encrypted: the panel, resource, page and record
// it shows and the user it was issued to. The browser only echoes the token back to the
// internal endpoints, which act on what the token says, never on what the request claims.
// PHP: SchemaContext.
type PageContext struct {
	Panel    string `json:"panel"`
	Resource string `json:"resource,omitempty"`
	// Page is `list`, `create`, `edit` or a custom page's name.
	Page     string `json:"page"`
	Record   any    `json:"record,omitempty"`
	User     string `json:"user"`
	IssuedAt int64  `json:"issued_at"`
	// Parent is a nested resource's parent record: `[parent slug, parent key]`.
	Parent []any `json:"parent,omitempty"`
}

// Seal encrypts the context with the application's key, stamping the issue time.
func (c PageContext) Seal(ctx context.Context) (string, error) {
	c.IssuedAt = date.Now(ctx).Unix()
	return crypt.Encrypt(ctx, c)
}

// TokenError is why a token was refused, with its HTTP status.
type TokenError struct {
	Status  int
	Message string
}

func (e *TokenError) Error() string { return e.Message }

// StatusCode is the HTTP status the request is refused with.
func (e *TokenError) StatusCode() int { return e.Status }

// OpenToken decrypts and checks a page's token for a panel and user: missing or not ours
// is a 400, another panel's or another user's a 403, an old one a 419 (as the PHP package
// answers).
func OpenToken(ctx context.Context, token, panel, user string) (PageContext, error) {
	if token == "" {
		return PageContext{}, &TokenError{Status: http.StatusBadRequest}
	}
	c, err := crypt.Decrypt[PageContext](ctx, token)
	if err != nil || c.Panel == "" || c.Page == "" {
		return PageContext{}, &TokenError{Status: http.StatusBadRequest}
	}
	if c.Panel != panel || c.User != user {
		return PageContext{}, &TokenError{Status: http.StatusForbidden}
	}
	if date.Now(ctx).Sub(time.Unix(c.IssuedAt, 0)) > TokenLifetime {
		return PageContext{}, &TokenError{Status: 419, Message: "This page has expired. Reload it and try again."}
	}
	return c, nil
}
