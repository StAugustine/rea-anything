package executor

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"time"
)

const (
	SampleLinkPath = "/api/executor/samples/"
	SampleLinkLife = maxRunSeconds * time.Second
)

var sampleKeyShape = regexp.MustCompile(`^[0-9a-f]{64}$`)

func SampleKey(token string) string {
	sum := sha256.Sum256([]byte("rea sample link\n" + token))
	return hex.EncodeToString(sum[:])
}

func ValidSampleKey(key string) bool {
	return sampleKeyShape.MatchString(key)
}

func sampleSignature(key, upload string, expires int64) []byte {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(upload + "\n" + strconv.FormatInt(expires, 10)))
	return mac.Sum(nil)
}

func SampleLink(base, key, upload string, expires time.Time) string {
	unix := expires.Unix()
	return base + SampleLinkPath + upload + "/" + strconv.FormatInt(unix, 10) + "/" + hex.EncodeToString(sampleSignature(key, upload, unix))
}

func SampleLinkValid(key, upload, expires, signature string, now time.Time) bool {
	if !ValidSampleKey(key) {
		return false
	}
	unix, err := strconv.ParseInt(expires, 10, 64)
	if err != nil {
		return false
	}
	at := time.Unix(unix, 0)
	if !at.After(now) || at.After(now.Add(SampleLinkLife)) {
		return false
	}
	presented, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	return hmac.Equal(presented, sampleSignature(key, upload, unix))
}
