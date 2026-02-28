package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"text/template"
)

var LOGGER = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

const RESPONSE_TEMPLATE = `
<table class="striped">
  <thead data-theme="dark">
    <tr><th scope="col">Header</th><th scope="col">Value</th></tr>
  </thead>
  <tbody>
  <tr>
    <td>X-User-Name</td><td>{{ .Name }}</td>
  </tr>
  <tr>
    <td>X-User-Email</td><td>{{ .Email }}</td>
  </tr>
  <tr>
    <td>X-User-Subject</td><td>{{ .Subject }}</td>
  </tr>
  <tr>
    <td>X-User-Scope</td><td>{{ .Scope }}</td>
  </tr>
  </tbody>
</table>
`

func main() {
	LOGGER.Info("Starting service")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", handleRequest)
	mux.HandleFunc("GET /healthcheck", healthCheck)

	LOGGER.Info("Listening on port 8080")
	http.ListenAndServe("0.0.0.0:8080", Wrap(LOGGER, mux))

}

type Wrapper struct {
	log    *slog.Logger
	origin http.Handler
}

func Wrap(log *slog.Logger, handler http.Handler) http.Handler {
	return &Wrapper{log: log, origin: handler}
}

func (svc *Wrapper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	svc.log.WithGroup("request").Info("HTTP ->", "method", r.Method, "path", r.URL.Path, "headers", r.Header)
	svc.origin.ServeHTTP(w, r)
}

func sendJson(w http.ResponseWriter, status int, data any) {
	LOGGER.WithGroup("response").Info("<- HTTP", "code", status, "type", "application/json")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func handleRequest(w http.ResponseWriter, r *http.Request) {
	LOGGER.WithGroup("response").Info("<- HTTP", "code", http.StatusOK, "type", "text/html")

	response := Response{
		Name:    r.Header.Get("X-User-Name"),
		Email:   r.Header.Get("X-User-Email"),
		Subject: r.Header.Get("X-User-Subject"),
		Scope:   r.Header.Get("X-User-Scope"),
	}
	tmpl, _ := template.New("user").Parse(RESPONSE_TEMPLATE)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	tmpl.Execute(w, response)
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	sendJson(w, http.StatusOK, "OK")
}

type Response struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Scope   string `json:"scope"`
}
