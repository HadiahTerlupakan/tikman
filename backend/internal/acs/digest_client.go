package acs

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

const basicScheme = "basic"

// DigestGet sends a GET to rawURL and, when it is challenged, retries once
// with user and pass (Digest, or Basic when that is what the CPE asks for).
// It returns the final status code.
func DigestGet(ctx context.Context, client *http.Client, rawURL, user, pass string) (int, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, err
	}
	resp, err := get(ctx, client, rawURL, "")
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return statusOf(resp), err
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	authz, ok := answerChallenge(challenge, user, pass, u.RequestURI())
	if !ok {
		return resp.StatusCode, nil
	}
	resp, err = get(ctx, client, rawURL, authz)
	return statusOf(resp), err
}

func answerChallenge(challenge, user, pass, uri string) (string, bool) {
	scheme, params, _ := strings.Cut(strings.TrimSpace(challenge), " ")
	if strings.EqualFold(scheme, basicScheme) {
		req := http.Request{Header: http.Header{}}
		req.SetBasicAuth(user, pass)
		return req.Header.Get("Authorization"), true
	}
	if !strings.EqualFold(scheme+" ", digestScheme) {
		return "", false
	}
	p := parseAuthParams(params)
	c := DigestCreds{Username: user, Realm: p["realm"], Nonce: p["nonce"], URI: uri}
	if strings.Contains(p["qop"], "auth") {
		c.QOP, c.NC, c.CNonce = "auth", "00000001", randomHex(8)
	}
	authz := `Digest username="` + c.Username + `", realm="` + c.Realm + `", nonce="` + c.Nonce +
		`", uri="` + c.URI + `", response="` + digestResponse(c, http.MethodGet, pass) + `"`
	if c.QOP != "" {
		authz += `, qop=auth, nc=` + c.NC + `, cnonce="` + c.CNonce + `"`
	}
	if opaque, ok := p["opaque"]; ok {
		authz += `, opaque="` + opaque + `"`
	}
	return authz + ", algorithm=MD5", true
}

func get(ctx context.Context, client *http.Client, rawURL, authz string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	return resp, nil
}

func statusOf(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}
