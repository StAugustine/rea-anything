package appid

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode"
	"unicode/utf8"
)

const (
	Android      = "android"
	IOS          = "ios"
	maxRawBytes  = 4 << 10
	versionRunes = 64
	buildRunes   = 32
	idBytes      = 16
)

var ErrRejected = errors.New("identity rejected")

var (
	androidPackage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	bundleID       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,254}$`)
	fingerprint    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	team           = regexp.MustCompile(`^[A-Z0-9]{10}$`)
)

type reported struct {
	Platform   string `json:"platform"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Build      string `json:"build"`
	Signer     string `json:"signer"`
	Verified   bool   `json:"verified"`
	Team       string `json:"team"`
}

type App struct {
	ID         string `json:"id"`
	Key        string `json:"-"`
	Platform   string `json:"platform"`
	Identifier string `json:"identifier"`
	Version    string `json:"version,omitempty"`
	Build      string `json:"build,omitempty"`
	Signer     string `json:"signer,omitempty"`
	Verified   bool   `json:"verified"`
	Team       string `json:"team,omitempty"`
}

func shown(value string, limit int) string {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > limit {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ""
		}
	}
	return value
}

func KeyOf(app App, jobID string) string {
	if app.Verified {
		return app.Platform + ":" + app.Identifier + ":" + app.Signer
	}
	return "unverified:" + jobID
}

func IDOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:idBytes])
}

func Accept(raw json.RawMessage, jobID string) (App, error) {
	if len(raw) == 0 || len(raw) > maxRawBytes {
		return App{}, fmt.Errorf("%w: %d bytes", ErrRejected, len(raw))
	}
	var said reported
	if err := json.Unmarshal(raw, &said); err != nil {
		return App{}, errors.Join(ErrRejected, err)
	}
	app := App{Platform: said.Platform, Identifier: said.Identifier, Version: shown(said.Version, versionRunes), Build: shown(said.Build, buildRunes)}
	switch said.Platform {
	case Android:
		if len(said.Identifier) > 255 || !androidPackage.MatchString(said.Identifier) {
			return App{}, fmt.Errorf("%w: package name", ErrRejected)
		}
		if said.Verified != (said.Signer != "") || (said.Verified && !fingerprint.MatchString(said.Signer)) {
			return App{}, fmt.Errorf("%w: a signer is a certificate fingerprint and comes only with a verified signature", ErrRejected)
		}
		app.Signer, app.Verified = said.Signer, said.Verified
	case IOS:
		if !bundleID.MatchString(said.Identifier) {
			return App{}, fmt.Errorf("%w: bundle identifier", ErrRejected)
		}
		if said.Verified || said.Signer != "" {
			return App{}, fmt.Errorf("%w: iOS signatures are not verified, so none may be claimed", ErrRejected)
		}
		if team.MatchString(said.Team) {
			app.Team = said.Team
		}
	default:
		return App{}, fmt.Errorf("%w: platform %q", ErrRejected, said.Platform)
	}
	app.Key = KeyOf(app, jobID)
	app.ID = IDOf(app.Key)
	return app, nil
}
