package checkoutsync

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"slices"
)

func Fingerprint(t Target) (string, error) {
	b, unlock, err := lockBase(t)
	if err != nil {
		return "", err
	}
	defer unlock()
	list, err := listCheckout(t.Checkout.Root, t.Withheld)
	if err != nil {
		return "", err
	}
	slices.Sort(list)
	sum := sha256.New()
	for _, p := range list {
		if !t.WithheldAllowed && t.Withheld.Withholds(p) {
			continue
		}
		v, _, err := senderVersion(filepath.Join(t.Checkout.Root, p), b.Files[p])
		if err != nil {
			return "", err
		}
		sum.Write([]byte(p + "\x00" + v + "\x00"))
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
