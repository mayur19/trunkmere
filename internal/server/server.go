// Package server is the HTTP front end: the query API used by tools and the
// web UI, and the static files for the UI. The object RPC between tiers is
// separate (TM-541). Only the health route works today; every query route
// answers 501 with the task that will implement it.
package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
)

type route struct {
	path string
	task string
	what string
}

var routes = []route{
	{"/api/refs", "TM-321", "list refs"},
	{"/api/log", "TM-322", "first-parent log page"},
	{"/api/changeset", "TM-323", "one changeset with its changes"},
	{"/api/file", "TM-324", "file contents at a revision"},
	{"/api/history", "TM-325", "path history"},
	{"/api/blame", "TM-326", "blame"},
	{"/api/diff", "TM-327", "tree diff and file diff"},
	{"/api/merge-base", "TM-328", "merge base"},
	{"/api/tree", "TM-329", "directory listing at a revision"},
}

// Handler returns the HTTP handler. webDir may be empty.
func Handler(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "routes": len(routes) + 1})
	})
	for _, rt := range routes {
		rt := rt
		mux.HandleFunc(rt.path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
				return
			}
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "not implemented: " + rt.what, "task": rt.task})
		})
	}
	if webDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(webDir)))
	}
	return localOnly(mux)
}

// localOnly accepts requests only for a loopback host and from pages served
// by this server, so a page on another site cannot read the API.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopback(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "host not allowed"})
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func loopback(hostport string) bool {
	h := hostport
	if x, _, err := net.SplitHostPort(hostport); err == nil {
		h = x
	}
	h = strings.Trim(h, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
