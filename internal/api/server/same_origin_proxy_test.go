package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsSameOrigin_BehindHTTPSProxy(t *testing.T) {
	req := &http.Request{
		Host:       "jav.example",
		RemoteAddr: "10.0.0.2:4000",
		Header:     http.Header{"X-Forwarded-Proto": {"https"}},
	}
	assert.True(t, isSameOrigin("https://jav.example", req, []string{"10.0.0.2"}))
	assert.False(t, isSameOrigin("https://jav.example", req, nil), "an untrusted sender cannot claim HTTPS")
}
