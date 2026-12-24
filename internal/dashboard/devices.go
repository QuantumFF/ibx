package dashboard

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	answer(w, api.Dashboard{Version: s.options.Version, Device: deviceOf(r).ID}, nil)
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	act(func(p api.Pair) (string, error) {
		key, err := s.options.Devices.Trade(p.Code, s.access.key(r), deviceName(r.UserAgent()))
		if err != nil {
			return "", err
		}
		s.access.keep(w, r, key)
		return "Paired this browser.", nil
	})(w, r)
}

func (s *Server) devices(url.Values) (any, error) {
	paired, err := s.options.Devices.Devices()
	list := make([]api.Device, 0, len(paired))
	for _, d := range paired {
		list = append(list, api.Device{ID: d.ID, Name: d.Name, Paired: d.Paired, Used: d.Used})
	}
	return list, err
}

func (s *Server) removeDevice(r api.RemoveDevice) (string, error) {
	removed, err := s.options.Devices.Remove(r.ID)
	if err != nil {
		return "", err
	}
	return "Removed " + removed.Name + ". It has to pair again to come back.", nil
}

type sign struct {
	in   string
	name string
}

var (
	browserSigns = []sign{{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}}
	systemSigns  = []sign{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}}
)

func deviceName(agent string) string {
	browser, system := "Browser", ""
	for _, s := range browserSigns {
		if strings.Contains(agent, s.in) {
			browser = s.name
			break
		}
	}
	for _, s := range systemSigns {
		if strings.Contains(agent, s.in) {
			system = " on " + s.name
			break
		}
	}
	return browser + system
}
