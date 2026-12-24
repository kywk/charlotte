//go:build !embedweb

package web

import "net/http"

// Handler leaves the API alone, so Go builds and tests do not need Node.
func Handler(api http.Handler) (http.Handler, error) { return api, nil }
