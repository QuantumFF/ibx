package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/QuantumFF/ibx/internal/pairing"
)

const (
	pairPath       = "/api/pair"
	cookieLastsFor = 400 * 24 * 60 * 60
)

type Access struct {
	local   string
	tailnet func() (string, error)
	devices pairing.Store
	cookie  string
}

type deviceKey struct{}

func deviceOf(r *http.Request) pairing.Device {
	d, _ := r.Context().Value(deviceKey{}).(pairing.Device)
	return d
}

func newAccess(o Options, port string) Access {
	return Access{local: o.Host + ":" + port, tailnet: o.Tailnet, devices: o.Devices, cookie: "ibx-dashboard-" + port}
}

func (a Access) Guard(shell *http.ServeMux, pair, data http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin, err := a.originFor(r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if origin == "" {
			http.Error(w, "This isn't an address of the dashboard. Run `ibx service status` to see them.", http.StatusForbidden)
			return
		}
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cache-Control", "no-store")
		if _, pattern := shell.Handler(r); pattern != "" {
			shell.ServeHTTP(w, r)
			return
		}
		if !fromOwnPage(r, origin) {
			http.Error(w, "The dashboard answers only its own pages.", http.StatusForbidden)
			return
		}
		if r.URL.Path == pairPath && r.Method == http.MethodPost {
			pair.ServeHTTP(w, r)
			return
		}
		key := a.key(r)
		device, known, renewed, err := a.devices.Recognise(key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !known {
			http.Error(w, "This browser isn't paired. Run `"+a.pairingCommand(r)+"` in a terminal on the computer that runs this dashboard, and open the link it prints.", http.StatusUnauthorized)
			return
		}
		if renewed {
			a.keep(w, r, key)
		}
		data.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deviceKey{}, device)))
	})
}

func (a Access) pairingCommand(r *http.Request) string {
	if r.Host == a.local {
		return "ibx dashboard"
	}
	return "ibx pair"
}

func (a Access) originFor(host string) (string, error) {
	if host == a.local {
		return "http://" + host, nil
	}
	tailnet, err := a.tailnet()
	if err != nil || tailnet == "" || !strings.EqualFold(host, tailnet) {
		return "", err
	}
	return "https://" + tailnet, nil
}

func fromOwnPage(r *http.Request, own string) bool {
	origin := r.Header.Get("Origin")
	if origin != "" && origin != own {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	return r.Method == http.MethodGet || r.Method == http.MethodHead || origin == own
}

func (a Access) key(r *http.Request) string {
	c, err := r.Cookie(a.cookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a Access) keep(w http.ResponseWriter, r *http.Request, key string) {
	http.SetCookie(w, &http.Cookie{
		Name: a.cookie, Value: key, Path: "/", MaxAge: cookieLastsFor,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.Host != a.local,
	})
}

func (a Access) stillPaired(r *http.Request) bool {
	_, known, _, err := a.devices.Recognise(a.key(r))
	return known && err == nil
}
