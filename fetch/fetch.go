// Package fetch does HTTP requests that expect a 2xx answer.
package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// StatusError is a non-2xx answer.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string { return e.Msg }

// HTTPStatus is the answer's status code: a 502, 503 or 504 means the service is away.
func (e *StatusError) HTTPStatus() int { return e.Code }

// IsNotFound reports whether err is a 404 answer.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// Boldly only talks to hosts on the tailnet, so it ignores HTTP_PROXY and
// friends: a proxy in the shell environment would answer instead of the service.
var client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}

// Do sends a request and returns the body of a 2xx response.
func Do(ctx context.Context, method, url string, header http.Header, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		return nil, &StatusError{Code: res.StatusCode, Msg: fmt.Sprintf("%s %s: %s (server %q: %.200s)", method, req.URL, res.Status, res.Header.Get("Server"), data)}
	}
	return data, nil
}

// JSON GETs url and decodes the JSON body into v.
func JSON(ctx context.Context, url string, header http.Header, v any) error {
	data, err := Do(ctx, http.MethodGet, url, header, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
