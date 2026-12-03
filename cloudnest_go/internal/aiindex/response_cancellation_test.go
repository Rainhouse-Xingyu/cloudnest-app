package aiindex

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type cancelAtResponseEOF struct {
	io.Reader
	cancel context.CancelFunc
}

func (r cancelAtResponseEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.cancel()
	}
	return n, err
}

func (cancelAtResponseEOF) Close() error { return nil }

type cancellationBoundaryTransport func(*http.Request) (*http.Response, error)

func (f cancellationBoundaryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// Force cancellation at exactly the successful EOF handoff. Repeating an HTTP
// timing race cannot guarantee this path. The injected transport exercises
// error precedence, not model quality or a real provider success.
func TestOllamaCancellationAtResponseBoundary(t *testing.T) {
	for _, body := range []string{"", "{", `{"value":"synthetic"}`} {
		t.Run(body, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			o, err := NewOllama("http://127.0.0.1:1", "fixture:latest")
			if err != nil {
				t.Fatal(err)
			}
			o.client.Transport = cancellationBoundaryTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: cancelAtResponseEOF{Reader: strings.NewReader(body), cancel: cancel}, Request: r}, nil
			})
			var out map[string]string
			if err := o.request(ctx, http.MethodGet, "/api/tags", nil, &out); !errors.Is(err, context.Canceled) {
				t.Fatal("response EOF hid cancellation", err)
			}
		})
	}
}
