package core

import (
	"fmt"
	"strings"
)

// VersioningStrategy defines how API versioning is applied.
type VersioningStrategy string

const (
	// URIVersioning prefixes routes with /v{version} (e.g. /v1/users).
	URIVersioning VersioningStrategy = "uri"
	// HeaderVersioning checks a request header for the version (e.g. Accept-Version: 1).
	HeaderVersioning VersioningStrategy = "header"
	// MediaTypeVersioning checks the Accept header for version in media type
	// (e.g. Accept: application/vnd.api.v1+json).
	MediaTypeVersioning VersioningStrategy = "media_type"
)

// VersioningConfig configures the API versioning strategy.
type VersioningConfig struct {
	Strategy VersioningStrategy
	// Header is the header name for HeaderVersioning. Default: "Accept-Version".
	Header string
}

// VersionGuard returns a Guard that checks the request matches the expected version.
// Used internally for header and media type versioning strategies.
func VersionGuard(config VersioningConfig, version string) Guard {
	header := config.Header
	if header == "" {
		header = "Accept-Version"
	}

	return GuardFunc(func(c Context) (bool, error) {
		switch config.Strategy {
		case HeaderVersioning:
			v := c.GetHeader(header)
			if v != version {
				return false, ErrNotFound(fmt.Sprintf("version '%s' not found", v))
			}
			return true, nil

		case MediaTypeVersioning:
			accept := c.GetHeader("Accept")
			if !MediaTypeAcceptsVersion(accept, version) {
				return false, ErrNotFound("unsupported media type version")
			}
			return true, nil

		default:
			// URI versioning doesn't need a guard — handled by prefix
			return true, nil
		}
	})
}

// MediaTypeAcceptsVersion reports whether the Accept header value contains the
// versioned media-type token "v{version}" as an exact token (e.g. "v1" in
// "application/vnd.api.v1+json"). Unlike a raw substring check, "v1" does not
// match a longer version such as "v10" or "v12", nor "v1.2".
func MediaTypeAcceptsVersion(accept, version string) bool {
	if version == "" {
		return false
	}
	token := "v" + version
	for start := 0; ; {
		idx := strings.Index(accept[start:], token)
		if idx < 0 {
			return false
		}
		begin := start + idx
		end := begin + len(token)
		beforeOK := begin == 0 || !isVersionAlphaNum(accept[begin-1])
		// The character after the token must not continue the version
		// ("v1" must not match "v12" or "v1.2").
		afterOK := end == len(accept) || (!isVersionAlphaNum(accept[end]) && accept[end] != '.')
		if beforeOK && afterOK {
			return true
		}
		start = begin + 1
	}
}

func isVersionAlphaNum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
