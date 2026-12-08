package alfakit

import (
	"context"
	"time"

	"go.laravel.com/crypt"
)

// tokenLifetime: older tokens are refused with a 419, which the client answers with a reload.
const tokenLifetime = 24 * time.Hour

// pageContext is what every page carries, encrypted. The browser only echoes it back to the
// internal endpoints, which act on what the token says, never on what the request claims.
type pageContext struct {
	Resource string `json:"resource"`
	Page     string `json:"page"` // list, create or edit
	Record   int64  `json:"record,omitempty"`
	User     int64  `json:"user"`
	IssuedAt int64  `json:"issued_at"`
}

func seal(ctx context.Context, c pageContext) (string, error) {
	c.IssuedAt = time.Now().Unix()
	return crypt.Encrypt(ctx, c)
}

// open returns the context, or the status to refuse the request with: 400 for a missing or
// foreign token, 403 for another user's, 419 for an old one.
func open(ctx context.Context, token string, user int64) (pageContext, int) {
	if token == "" {
		return pageContext{}, 400
	}
	c, err := crypt.Decrypt[pageContext](ctx, token)
	if err != nil {
		return pageContext{}, 400
	}
	if c.User != user {
		return pageContext{}, 403
	}
	if time.Since(time.Unix(c.IssuedAt, 0)) > tokenLifetime {
		return pageContext{}, 419
	}
	return c, 0
}
