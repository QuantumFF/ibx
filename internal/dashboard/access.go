package dashboard

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
)

const keyParameter = "key"

type Access struct {
	secret string
	origin string
	host   string
	cookie string
}

func newAccess(host, port string) (Access, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return Access{}, err
	}
	authority := host + ":" + port
	return Access{secret: hex.EncodeToString(b), origin: "http://" + authority, host: authority, cookie: "ibx-dashboard-" + port}, nil
}

func (a Access) Link(path string) string {
	return a.origin + path + "?" + url.Values{keyParameter: {a.secret}}.Encode()
}

func (a Access) matches(secret string) bool {
	return subtle.ConstantTimeCompare([]byte(secret), []byte(a.secret)) == 1
}

func (a Access) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.fromThisPage(r) {
			refuse(w)
			return
		}
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cache-Control", "no-store")
		query := r.URL.Query()
		if query.Has(keyParameter) {
			if r.Method != http.MethodGet || !a.matches(query.Get(keyParameter)) {
				refuse(w)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: a.cookie, Value: a.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			query.Del(keyParameter)
			target := url.URL{Path: r.URL.Path, RawQuery: query.Encode()}
			http.Redirect(w, r, target.String(), http.StatusSeeOther)
			return
		}
		if c, err := r.Cookie(a.cookie); err != nil || !a.matches(c.Value) {
			refuse(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a Access) fromThisPage(r *http.Request) bool {
	if r.Host != a.host {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin != "" && origin != a.origin {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && origin != a.origin {
		return false
	}
	return true
}

func refuse(w http.ResponseWriter) {
	http.Error(w, "This dashboard answers only the page that its opening link started. Run `ibx dashboard` for a new link.", http.StatusForbidden)
}
