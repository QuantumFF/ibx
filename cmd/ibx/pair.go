package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/pairing"
	"github.com/QuantumFF/ibx/internal/terminal"
	"rsc.io/qr"
)

const (
	quietZone  = 2
	darkOnPale = "\x1b[30;107m"
	plain      = "\x1b[0m"
)

func pairDevice() error {
	if !terminal.Is(os.Stdin) {
		return errors.New("ibx pair lets a browser approve commands, so it runs only in an interactive terminal")
	}
	s, err := runningService()
	if err != nil {
		return err
	}
	local, tailnet, err := s.Addresses()
	if err != nil {
		return err
	}
	if tailnet == "" {
		link, err := pairingLink(local)
		if err != nil {
			return err
		}
		fmt.Printf("Open this link in a browser on this computer:\n\n%s\n\nIt works once, in the next 5 minutes. To pair your phone or another computer, run `ibx service tailscale on` first.\n", link)
		return nil
	}
	link, err := pairingLink(tailnet)
	if err != nil {
		return err
	}
	code, err := qr.Encode(link, qr.L)
	if err != nil {
		return err
	}
	fmt.Println("Scan this with a phone on your tailnet, or open the link in a browser on any computer there:")
	fmt.Println()
	if err := drawQR(os.Stdout, code); err != nil {
		return err
	}
	fmt.Printf("\n%s\n\nIt works once, in the next 5 minutes.\n", link)
	return nil
}

func pairingLink(address string) (string, error) {
	code, err := pairing.NewStore(resolveDirs().State).NewCode()
	return address + "/pair#" + code, err
}

func drawQR(w io.Writer, code *qr.Code) error {
	var drawn strings.Builder
	for y := -quietZone; y < code.Size+quietZone; y += 2 {
		drawn.WriteString(darkOnPale)
		for x := -quietZone; x < code.Size+quietZone; x++ {
			switch upper, lower := code.Black(x, y), code.Black(x, y+1); {
			case upper && lower:
				drawn.WriteString("█")
			case upper:
				drawn.WriteString("▀")
			case lower:
				drawn.WriteString("▄")
			default:
				drawn.WriteString(" ")
			}
		}
		drawn.WriteString(plain + "\n")
	}
	_, err := io.WriteString(w, drawn.String())
	return err
}
