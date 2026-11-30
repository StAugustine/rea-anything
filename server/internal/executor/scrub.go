package executor

import "bytes"

var scrubMask = []byte("[redacted]")

type scrubber struct {
	secret []byte
	held   []byte
}

func newScrubber(secret string) *scrubber {
	return &scrubber{secret: []byte(secret)}
}

func (s *scrubber) push(p []byte) []byte {
	if len(s.secret) == 0 {
		return append([]byte{}, p...)
	}
	data := bytes.ReplaceAll(append(s.held, p...), s.secret, scrubMask)
	keep := s.partialTail(data)
	s.held = append([]byte{}, data[len(data)-keep:]...)
	return data[:len(data)-keep]
}

func (s *scrubber) partialTail(data []byte) int {
	for keep := min(len(s.secret)-1, len(data)); keep > 0; keep-- {
		if bytes.HasSuffix(data, s.secret[:keep]) {
			return keep
		}
	}
	return 0
}

func (s *scrubber) flush() []byte {
	rest := s.held
	s.held = nil
	return rest
}

func (s *scrubber) text(t string) string {
	if len(s.secret) == 0 {
		return t
	}
	return string(bytes.ReplaceAll([]byte(t), s.secret, scrubMask))
}
