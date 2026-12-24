package dirs

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
)

const (
	DevelopmentVersion = "dev"
	PreviousBuild      = ".previous"
)

type Dirs struct {
	Config   string
	State    string
	Mirrors  string
	Helpers  string
	Machine  string
	Sockets  string
	Keyring  string
	Launcher string
	Units    string
	Service  string
}

func Resolve(version string, getenv func(string) string) (Dirs, error) {
	name := "ibx"
	if version == DevelopmentVersion {
		name = "ibx-dev"
	}
	home := getenv("HOME")
	config, err := pick(getenv("IBX_CONFIG_DIR"), getenv("XDG_CONFIG_HOME"), home, ".config", name)
	if err != nil {
		return Dirs{}, err
	}
	state, err := pick(getenv("IBX_STATE_DIR"), getenv("XDG_STATE_HOME"), home, filepath.Join(".local", "state"), name)
	if err != nil {
		return Dirs{}, err
	}
	machine := path.Join(".local", "state", name)
	mirrors := getenv("IBX_MIRROR_DIR")
	if mirrors == "" {
		mirrors = path.Join(machine, "mirrors")
	}
	return Dirs{Config: config, State: state, Mirrors: mirrors, Helpers: path.Join(machine, "helpers"), Machine: machine, Sockets: sockets(getenv("XDG_RUNTIME_DIR"), name), Keyring: name, Launcher: launcher(getenv("XDG_DATA_HOME"), home, name), Units: units(getenv("XDG_CONFIG_HOME"), home), Service: name + "-dashboard.service"}, nil
}

func launcher(data, home, name string) string {
	file := filepath.Join("applications", name+"-dashboard.desktop")
	switch {
	case filepath.IsAbs(data):
		return filepath.Join(data, file)
	case home != "":
		return filepath.Join(home, ".local", "share", file)
	}
	return ""
}

func units(config, home string) string {
	switch {
	case filepath.IsAbs(config):
		return filepath.Join(config, "systemd", "user")
	case home != "":
		return filepath.Join(home, ".config", "systemd", "user")
	}
	return ""
}

func sockets(runtime, name string) string {
	if filepath.IsAbs(runtime) {
		return filepath.Join(runtime, name)
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d", name, os.Getuid()))
}

func pick(override, xdg, home, fallback, name string) (string, error) {
	switch {
	case override != "":
		return override, nil
	case filepath.IsAbs(xdg):
		return filepath.Join(xdg, name), nil
	case home != "":
		return filepath.Join(home, fallback, name), nil
	}
	return "", errors.New("HOME is not set, so ibx can't find its folders; set HOME, or IBX_CONFIG_DIR and IBX_STATE_DIR")
}
