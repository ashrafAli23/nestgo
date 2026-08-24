package core

// Optional response-introspection capabilities.
//
// Adapter contexts MAY implement these interfaces in addition to [Context].
// Middleware that wants the extra capability type-asserts and degrades
// gracefully when the adapter does not support it:
//
//	if rr, ok := c.(core.ResponseResetter); ok {
//	    rr.ResetResponse()
//	}

// ResponseResetter is implemented by adapter contexts that can discard a
// buffered, not-yet-sent response (status, headers, and body) so that a
// middleware can replace it — e.g. the ETag middleware converting a
// buffered 200 into a 304 Not Modified.
type ResponseResetter interface {
	// ResetResponse discards the buffered response body and status.
	// It has no effect once the response has been streamed to the client.
	ResetResponse()
}

// ResponseHeaderReader is implemented by adapter contexts that can read
// back response headers set during handler execution — e.g. the
// Idempotency middleware capturing Content-Type for faithful replays.
type ResponseHeaderReader interface {
	// ResponseHeader returns the current value of a response header,
	// or "" if unset.
	ResponseHeader(key string) string
}

// SameSiteCookieSetter is implemented by adapter contexts that can set a
// cookie with an explicit SameSite attribute ("Lax", "Strict", or "None").
// Middleware should prefer this over [Context.SetCookie] when available —
// e.g. the CSRF middleware hardening its double-submit cookie.
type SameSiteCookieSetter interface {
	SetCookieSameSite(name, value string, maxAge int, path, domain string, secure, httpOnly bool, sameSite string)
}
