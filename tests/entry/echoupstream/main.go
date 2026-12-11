// Command echoupstream is a test-only upstream for the entry header-policy
// check. It listens where the entry expects the API (:8080) and web (:3000)
// upstreams and answers every request with the method, path and request
// headers it received, so a test can observe exactly what Nginx forwarded.
// It runs only inside the task-owned `wslab-entrytest` Compose project.
// WSLAB_ECHO_8080_NAME renames the :8080 upstream so a second instance can
// stand in for Keycloak (same port, different host).
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	handler := func(upstream string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"upstream": upstream,
				"method":   r.Method,
				"path":     r.URL.Path,
				"host":     r.Host,
				"headers":  r.Header,
			})
		})
	}
	api := "api"
	if v := os.Getenv("WSLAB_ECHO_8080_NAME"); v != "" {
		api = v
	}
	for addr, name := range map[string]string{":8080": api, ":3000": "web"} {
		srv := &http.Server{Addr: addr, Handler: handler(name), ReadHeaderTimeout: 5 * time.Second}
		go func() { log.Fatal(srv.ListenAndServe()) }()
	}
	select {}
}
