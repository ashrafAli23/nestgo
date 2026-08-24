package core

import "errors"

// ExceptionFilter handles errors for specific routes or controllers.
// CanHandle returns true if this filter should handle the error.
// Handle formats and sends the error response.
type ExceptionFilter interface {
	CanHandle(err error) bool
	Handle(c Context, err error)
}

// UseFilters converts exception filters into a MiddlewareFunc.
// The first filter whose CanHandle returns true handles the error.
// If none match, the error propagates to the global ErrorHandler.
func UseFilters(filters ...ExceptionFilter) MiddlewareFunc {
	return func(next HandlerFunc) HandlerFunc {
		return func(c Context) error {
			err := next(c)
			if err == nil {
				return nil
			}
			for _, f := range filters {
				if f.CanHandle(err) {
					f.Handle(c, err)
					return nil
				}
			}
			return err
		}
	}
}

// HTTPErrorFilter handles all *HTTPError (including wrapped ones) with a
// custom formatter. When Formatter is nil, it falls back to the default
// error format instead of panicking.
type HTTPErrorFilter struct {
	Formatter func(c Context, httpErr *HTTPError)
}

func (f *HTTPErrorFilter) CanHandle(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr)
}

func (f *HTTPErrorFilter) Handle(c Context, err error) {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || f.Formatter == nil {
		DefaultErrorHandler(c, err)
		return
	}
	f.Formatter(c, httpErr)
}
