package executor

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

const (
	SampleLinkPath = "/api/executor/samples/"
	SampleLinkLife = 15 * time.Minute
)

func sampleLinkKey(token string) []byte {
	sum := sha256.Sum256([]byte("rea sample link\n" + token))
	return sum[:]
}

func sampleSignature(token, upload string, expires int64) []byte {
	mac := hmac.New(sha256.New, sampleLinkKey(token))
	mac.Write([]byte(upload + "\n" + strconv.FormatInt(expires, 10)))
	return mac.Sum(nil)
}

func SampleLink(base, token, upload string, expires time.Time) string {
	unix := expires.Unix()
	return base + SampleLinkPath + upload + "/" + strconv.FormatInt(unix, 10) + "/" + hex.EncodeToString(sampleSignature(token, upload, unix))
}

func SampleLinkValid(token, upload, expires, signature string, now time.Time) bool {
	if len(token) < minTokenBytes {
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
	return hmac.Equal(presented, sampleSignature(token, upload, unix))
}
