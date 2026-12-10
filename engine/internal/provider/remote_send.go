package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// RemoteSend asks p's gateway, with its key, a request that may carry body,
// waiting wait at most, and gives back the body of a 2xx answer; any other
// is an error that says what to do about it. missing is the word for a
// remote that doesn't serve the path (an older agentferry, or a proxy that
// doesn't pass it). It goes through p's own transport, as its model calls
// do: its proxy, its client certificate and the server certificate it
// trusts.
func RemoteSend(ctx context.Context, p Provider, method, path string, body []byte, wait time.Duration, max int64, missing string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(p.Via(ctx), wait)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.Anthropic+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	p.signRemote(req, p.Key)
	res, err := p.Do(http.DefaultClient, req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", errRemoteUnreachable, remoteName(p), err)
	}
	defer res.Body.Close()
	return remoteBodyRead(ctx, p, res, max, missing)
}
