package main

import (
	"net/http"

	"github.com/matrixorigin/matrixflow/sdk/cli/internal/trace"
)

func runtimeHTTPClient() *http.Client {
	return &http.Client{
		Transport:     runtimeTransport{},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type runtimeTransport struct{}

func (transport runtimeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	trace.Inject(request)
	return http.DefaultTransport.RoundTrip(request)
}
