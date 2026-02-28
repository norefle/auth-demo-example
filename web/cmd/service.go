package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/template"

	"github.com/golang-jwt/jwt"
)

var LOGGER = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", handleIndex)
	mux.HandleFunc("GET /index.html", handleIndex)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /healthcheck", healthCheck)
	mux.HandleFunc("GET /callback", handleCallback)
	mux.HandleFunc("GET /request", handleJsRequest)
	mux.HandleFunc("GET /request/worker", handleJsWorkerRequest)

	LOGGER.Info("Listening on port 8080")
	http.ListenAndServe("0.0.0.0:8080", Wrap(LOGGER, mux))

}

// Routing handles

func handleIndex(w http.ResponseWriter, r *http.Request) {
	sendHtml(w, "template/index.tmpl", "nothing")
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	sendJson(w, http.StatusOK, "OK")
}

func handleCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if len(code) <= 0 {
		sendJson(w, http.StatusInternalServerError, fmt.Errorf("no code received"))
		return
	}

	tokenUrl := fmt.Sprintf("%s/realms/auth-demo-realm/protocol/openid-connect/token", os.Getenv("AUTH_BASE_URL"))
	body := url.Values{}
	body.Add("grant_type", "authorization_code")
	body.Add("code", code)
	body.Add("redirect_uri", os.Getenv("SELF_CALLBACK_URL"))

	req, err := http.NewRequest("POST", tokenUrl, strings.NewReader(body.Encode()))
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Add("Authorization", "Basic "+auth(os.Getenv("CLIENT_ID"), os.Getenv("CLIENT_PWD")))

	tlsConf, err := certificate()
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}

	client := http.Client{Transport: &http.Transport{TLSClientConfig: tlsConf}}
	response, err := client.Do(req)
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}

	var token TokenResponse
	err = json.NewDecoder(response.Body).Decode(&token)
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    token.AccessToken,
		MaxAge:   token.Expires,
		Secure:   true,
		SameSite: http.SameSiteDefaultMode,
		HttpOnly: false,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    token.RereshToken,
		MaxAge:   token.RefreshExpires,
		Secure:   true,
		SameSite: http.SameSiteDefaultMode,
		HttpOnly: true,
	})
	w.Header().Set("Location", "/")
	w.WriteHeader(http.StatusFound)
}

func handleJsRequest(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("token"); err != nil {
		sendHtml(w, "template/nocookie-card.tmpl", err.Error())
	} else {
		token, _ := jwt.Parse(cookie.Value, nil)
		sendHtml(w, "template/cookie-card.tmpl", token)
	}
}

func handleJsWorkerRequest(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("token"); err != nil {
		sendHtml(w, "template/nocookie-card.tmpl", err.Error())
	} else {
		internalRequest, _ := http.NewRequest("GET", "http://internal-worker-sidecar:8080/api/status", nil)
		internalRequest.Header.Set("Authorization", fmt.Sprintf("Bearer %s", cookie.Value))
		result, err := http.DefaultClient.Do(internalRequest.WithContext(r.Context()))
		if err != nil {
			LOGGER.Error("Failed to retrieve data", "cause", err)
			sendHtml(w, "template/nocookie-card.tmpl", err.Error())
			return
		}

		LOGGER.Info("Retrieve data", "status", result.StatusCode, "headers", result.Header)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(result.StatusCode)
		buffer := new(bytes.Buffer)
		_, err = buffer.ReadFrom(result.Body)
		if err != nil {
			sendHtml(w, "template/nocookie-card.tmpl", err.Error())
			return

		}
		w.Write(buffer.Bytes())
	}
}

// Response utils

func sendJson(w http.ResponseWriter, status int, data any) {
	LOGGER.WithGroup("response").Info("<- HTTP", "code", status, "type", "application/json")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func sendHtml(w http.ResponseWriter, name string, data any) {
	content, err := os.ReadFile(name)
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}
	tmpl, err := template.New(name).Parse(string(content))
	if err != nil {
		sendJson(w, http.StatusInternalServerError, err)
		return
	}

	LOGGER.WithGroup("response").Info("<- HTTP", "code", http.StatusOK, "type", "text/html")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	tmpl.Execute(w, data)
}

// Auth and token utils

func auth(user string, pwd string) string {
	auth := user + ":" + pwd
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

func certificate() (*tls.Config, error) {
	file, err := os.ReadFile("/opt/certs/ca.crt")
	if err != nil {
		return nil, err
	}
	data, _ := pem.Decode(file)
	if data == nil {
		return nil, fmt.Errorf("failed to decode CA certificate")
	}
	cert, err := x509.ParseCertificate(data.Bytes)
	if err != nil {
		return nil, err
	}

	conf := &tls.Config{}
	conf.RootCAs = x509.NewCertPool()
	conf.RootCAs.AddCert(cert)

	return conf, nil
}

type TokenResponse struct {
	AccessToken    string `json:"access_token"`
	Expires        int    `json:"expires_in"`
	RereshToken    string `json:"refresh_token"`
	RefreshExpires int    `json:"refresh_expires_in"`
	Scope          string `json:"scope"`
	Type           string `json:"token_type"`
}

// Other utils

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
