package netease

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// A program detail answers with the radio its episode belongs to, which
// message notifications need because podcast pages are keyed by radio.
func TestProgramRadio(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	seen := make(chan string, 1)
	httpClient = &http.Client{Transport: weapiTransport(func(r *http.Request) (*http.Response, error) {
		seen <- r.URL.Path + "?" + r.URL.Query().Encode()
		body := `{"code":200,"program":{"radio":{"id":336355127}}}`
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	radio, err := ProgramRadio(1367665101)
	if err != nil || radio != 336355127 {
		t.Fatalf("radio %d, %v", radio, err)
	}
	if got := <-seen; got != "/api/dj/program/detail?id=1367665101" {
		t.Fatalf("request %s", got)
	}
}
