package server

import (
	"io/fs"
	"net/http"
)

// WithWeb serves the web build of the app from web at /, next to api.
// /v1/ and /healthz always go to api, so a file can never be served in
// place of an endpoint or without the token.
func WithWeb(api http.Handler, web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/", api)
	mux.Handle("/healthz", api)
	mux.Handle("/", http.FileServerFS(web))
	return mux
}
