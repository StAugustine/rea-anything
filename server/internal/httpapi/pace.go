package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	defaultBodyGrace = time.Minute
	defaultBodyFloor = 16 << 10
)

type BodyPace struct {
	Grace          time.Duration
	FloorPerSecond int64
}

func (p BodyPace) orDefault() BodyPace {
	if p.Grace <= 0 {
		p.Grace = defaultBodyGrace
	}
	if p.FloorPerSecond <= 0 {
		p.FloorPerSecond = defaultBodyFloor
	}
	return p
}

type pacedBody struct {
	io.ReadCloser
	pace     BodyPace
	control  *http.ResponseController
	started  time.Time
	received int64
	settled  bool
}

func paced(w http.ResponseWriter, r *http.Request, pace BodyPace) error {
	body := &pacedBody{ReadCloser: r.Body, pace: pace.orDefault(), control: http.NewResponseController(w), started: time.Now()}
	if err := body.extend(); err != nil {
		return err
	}
	r.Body = body
	return nil
}

func (b *pacedBody) deadline() time.Time {
	allowed := b.pace.Grace + time.Duration(b.received/b.pace.FloorPerSecond)*time.Second
	return b.started.Add(allowed)
}

func (b *pacedBody) extend() error {
	return ignoreUnsupported(b.control.SetReadDeadline(b.deadline()))
}

func (b *pacedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.received += int64(n)
	if b.settled || (n == 0 && err == nil) {
		return n, err
	}
	if err == io.EOF {
		b.settled = true
		if clearErr := ignoreUnsupported(b.control.SetReadDeadline(time.Time{})); clearErr != nil {
			return n, clearErr
		}
		return n, err
	}
	if extendErr := b.extend(); extendErr != nil && err == nil {
		return n, extendErr
	}
	return n, err
}

func ignoreUnsupported(err error) error {
	if errors.Is(err, http.ErrNotSupported) {
		return nil
	}
	return err
}
