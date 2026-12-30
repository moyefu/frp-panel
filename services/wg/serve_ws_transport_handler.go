//go:build !windows
// +build !windows

package wg

import (
	"net/http"
)

func newWSTransportHTTPHandler(
	handle func(http.ResponseWriter, *http.Request) error,
	report func(error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := handle(w, r); err != nil && report != nil {
			report(err)
		}
	}
}
