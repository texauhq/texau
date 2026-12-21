package grpc

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestGRPCListenAddressDefaultsToLoopback(t *testing.T) {
	address, err := grpcListenAddress("", "")

	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:5050", address)
}

func TestGRPCListenAddressAllowsLoopbackAndPrivate(t *testing.T) {
	cases := []struct {
		host string
		port string
		want string
	}{
		{host: "localhost", port: "5050", want: "localhost:5050"},
		{host: "127.0.0.1", port: "5050", want: "127.0.0.1:5050"},
		{host: "::1", port: "5050", want: "[::1]:5050"},
		{host: "10.1.2.3", port: "5050", want: "10.1.2.3:5050"},
		{host: "192.168.1.9", port: "5051", want: "192.168.1.9:5051"},
		{host: "172.16.0.4", port: "5050", want: "172.16.0.4:5050"},
	}

	for _, tc := range cases {
		address, err := grpcListenAddress(tc.host, tc.port)
		require.NoError(t, err, tc.host)
		assert.Equal(t, tc.want, address, tc.host)
	}
}

func TestGRPCListenAddressRejectsPublicAndUnspecified(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "::", "8.8.8.8", "169.254.169.254", "metadata.google.internal"} {
		address, err := grpcListenAddress(host, "5050")
		require.Error(t, err, host)
		assert.Empty(t, address, host)
	}
}

func TestNewGRPCServerDoesNotRegisterReflection(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	result, err := NewGRPCServer(ServerParams{Logger: logger, Config: &entities.Config{}})
	require.NoError(t, err)
	t.Cleanup(func() { result.Server.Stop() })

	info := result.Server.GetServiceInfo()
	for _, name := range []string{
		"grpc.reflection.v1.ServerReflection",
		"grpc.reflection.v1alpha.ServerReflection",
	} {
		if _, ok := info[name]; ok {
			t.Fatalf("reflection service %s is registered", name)
		}
	}
}

func TestGRPCListenAddressPrivateUsesFirstPrivateInterface(t *testing.T) {
	orig := interfaceAddrs
	t.Cleanup(func() { interfaceAddrs = orig })
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
			&net.IPNet{IP: net.ParseIP("10.0.3.17"), Mask: net.CIDRMask(24, 32)},
		}, nil
	}

	address, err := grpcListenAddress("private", "5050")

	require.NoError(t, err)
	assert.Equal(t, "10.0.3.17:5050", address)
}

func TestGRPCListenAddressPrivateFailsWithoutPrivateInterface(t *testing.T) {
	orig := interfaceAddrs
	t.Cleanup(func() { interfaceAddrs = orig })
	interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)}}, nil
	}

	address, err := grpcListenAddress("private", "5050")

	require.Error(t, err)
	assert.Empty(t, address)
}
