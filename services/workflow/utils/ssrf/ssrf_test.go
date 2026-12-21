package ssrf

import (
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr string
	}{
		{name: "aws metadata", url: "http://169.254.169.254/latest/meta-data/", wantErr: "cloud metadata endpoint"},
		{name: "gcp metadata", url: "http://metadata.google.internal/", wantErr: "cloud metadata endpoint"},
		{name: "ecs credentials", url: "http://169.254.170.2/v2/credentials/", wantErr: "private/reserved IP range"},
		{name: "loopback", url: "http://127.0.0.1:8080/", wantErr: "private/reserved IP range"},
		{name: "private range", url: "http://10.0.0.1/", wantErr: "private/reserved IP range"},
		{name: "ipv6 loopback", url: "http://[::1]/", wantErr: "private/reserved IP range"},
		{name: "file scheme", url: "file:///etc/passwd", wantErr: "only http:// and https:// schemes are allowed"},
		{name: "embedded credentials", url: "http://user:pass@example.com/", wantErr: "embedded credentials are not allowed"},
		{name: "no hostname", url: "http:///path", wantErr: "URL must have a hostname"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorContains(t, ValidateURL(tt.url), tt.wantErr)
		})
	}
}

func TestIsIPAllowed(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{ip: "127.0.0.1", want: false},
		{ip: "10.1.2.3", want: false},
		{ip: "172.16.0.1", want: false},
		{ip: "192.168.1.1", want: false},
		{ip: "169.254.169.254", want: false},
		{ip: "::1", want: false},
		{ip: "::", want: false},
		{ip: "0.0.0.0", want: false},
		{ip: "224.0.0.1", want: false},
		{ip: "64:ff9b::a00:1", want: false},
		{ip: "fd00:ec2::254", want: false},
		{ip: "8.8.8.8", want: true},
		{ip: "2001:4860:4860::8888", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			assert.Equal(t, tt.want, IsIPAllowed(net.ParseIP(tt.ip)))
		})
	}
}

func TestNewClientCheckRedirect(t *testing.T) {
	client := NewClient(60 * time.Second)
	require.NotNil(t, client.CheckRedirect)

	redirect, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:1/", nil)
	require.NoError(t, err)

	err = client.CheckRedirect(redirect, nil)
	assert.ErrorContains(t, err, "redirect target blocked by security policy")
}
