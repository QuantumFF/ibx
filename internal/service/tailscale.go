package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const tailscaleLimit = 30 * time.Second

type tailscaleStatus struct {
	BackendState string
	CertDomains  []string
	Self         struct{ DNSName string }
}

type serveStatus struct {
	TCP map[string]json.RawMessage
	Web map[string]struct {
		Handlers map[string]struct{ Proxy string }
	}
}

func (s Service) TailscaleOn() (string, error) {
	chosen, err := s.load()
	if err != nil {
		return "", err
	}
	name, err := tailnetName()
	if err != nil {
		return "", err
	}
	taken, ours, err := serves(name, chosen.Port)
	if err != nil {
		return "", err
	}
	if taken && !ours {
		return "", fmt.Errorf("tailscale already serves something else on port %d. Choose another port for the dashboard with `ibx service install --port PORT`", chosen.Port)
	}
	if !ours {
		if _, err := tailscale("serve", "--bg", "--https="+strconv.Itoa(chosen.Port), target(chosen.Port)); err != nil {
			return "", err
		}
	}
	chosen.Tailnet = name
	if err := s.save(chosen); err != nil {
		return "", err
	}
	return fmt.Sprintf("Devices on your tailnet reach the dashboard at https://%s:%d.\nPair one with `ibx pair`.", name, chosen.Port), nil
}

func (s Service) TailscaleOff() (string, error) {
	chosen, err := s.load()
	if err != nil {
		return "", err
	}
	if chosen.Tailnet != "" {
		_, ours, err := serves(chosen.Tailnet, chosen.Port)
		if err != nil {
			return "", err
		}
		if ours {
			if _, err := tailscale("serve", "--https="+strconv.Itoa(chosen.Port), "off"); err != nil {
				return "", err
			}
		}
		chosen.Tailnet = ""
		if err := s.save(chosen); err != nil {
			return "", err
		}
	}
	return "Only browsers on this computer reach the dashboard now.", nil
}

func tailnetName() (string, error) {
	out, err := tailscale("status", "--json")
	if err != nil {
		return "", err
	}
	var status tailscaleStatus
	if err := json.Unmarshal(out, &status); err != nil {
		return "", fmt.Errorf("reading what tailscale status said: %w", err)
	}
	name := strings.TrimSuffix(status.Self.DNSName, ".")
	switch {
	case status.BackendState != "Running" || name == "":
		return "", errors.New("this computer isn't connected to Tailscale. Run `tailscale up` first")
	case len(status.CertDomains) == 0:
		return "", errors.New("your tailnet gives out no HTTPS certificates. Turn on HTTPS at https://login.tailscale.com/admin/dns first")
	}
	return name, nil
}

func serves(name string, port int) (taken, ours bool, err error) {
	out, err := tailscale("serve", "status", "--json")
	if err != nil {
		return false, false, err
	}
	var status serveStatus
	if err := json.Unmarshal(out, &status); err != nil {
		return false, false, fmt.Errorf("reading what tailscale serve status said: %w", err)
	}
	number := strconv.Itoa(port)
	_, taken = status.TCP[number]
	handlers := status.Web[name+":"+number].Handlers
	return taken, len(handlers) == 1 && handlers["/"].Proxy == target(port), nil
}

func target(port int) string {
	return "http://127.0.0.1:" + strconv.Itoa(port)
}

func tailscale(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tailscaleLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tailscale", args...)
	var said strings.Builder
	cmd.Stderr = &said
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("there is no tailscale on PATH. Install Tailscale and connect this computer first")
	}
	if err != nil {
		return nil, fmt.Errorf("tailscale %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(said.String()+string(out)))
	}
	return out, nil
}
