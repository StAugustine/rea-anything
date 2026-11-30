package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type Origin string

const (
	FromNothing Origin = ""
	FromIOS     Origin = "ios_app"
	FromMac     Origin = "mac_app"
)

type Intent struct {
	Kind          string `json:"kind"`
	InsideArchive bool   `json:"inside_archive"`
	Origin        Origin `json:"origin"`
	Encrypted     bool   `json:"encrypted"`
}

var errDetailOutsideArchive = errors.New("origin and encryption only describe a program taken out of an archive")

func (i Intent) Profile() (Profile, error) {
	if !i.InsideArchive {
		if i.Origin != FromNothing || i.Encrypted {
			return Profile{}, errDetailOutsideArchive
		}
		found, ok := For(i.Kind)
		if !ok {
			return Profile{}, fmt.Errorf("no analysis profile for kind %q", i.Kind)
		}
		return found, nil
	}
	found, ok := InsideArchive(i.Kind)
	if !ok {
		return Profile{}, fmt.Errorf("no analysis profile for kind %q inside an archive", i.Kind)
	}
	switch i.Origin {
	case FromNothing:
	case FromIOS:
		found = found.FromIOSApp()
	case FromMac:
		found = found.FromMacApp()
	default:
		return Profile{}, fmt.Errorf("unknown origin %q", i.Origin)
	}
	if i.Encrypted {
		found = found.WithEncryptedCode()
	}
	return found, nil
}

func Intents() []Intent {
	var all []Intent
	for _, kind := range Kinds() {
		all = append(all, Intent{Kind: kind})
	}
	for _, kind := range unpackableInside {
		for _, origin := range []Origin{FromNothing, FromIOS, FromMac} {
			for _, encrypted := range []bool{false, true} {
				all = append(all, Intent{Kind: string(kind), InsideArchive: true, Origin: origin, Encrypted: encrypted})
			}
		}
	}
	return all
}

type realized struct {
	Intent  Intent   `json:"intent"`
	Profile Profile  `json:"profile"`
	Command []string `json:"command"`
}

func Digest() (string, error) {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	for _, intent := range Intents() {
		found, err := intent.Profile()
		if err != nil {
			return "", fmt.Errorf("intent %+v: %w", intent, err)
		}
		if err := encoder.Encode(realized{Intent: intent, Profile: found, Command: found.Command()}); err != nil {
			return "", err
		}
	}
	if err := encoder.Encode(InspectArchive()); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func PeakMemory() (int64, error) {
	var peak int64
	for _, intent := range Intents() {
		found, err := intent.Profile()
		if err != nil {
			return 0, err
		}
		peak = max(peak, found.MemoryBytes)
		for _, tier := range found.Tiers {
			peak = max(peak, tier.MemoryBytes)
		}
	}
	return peak, nil
}
