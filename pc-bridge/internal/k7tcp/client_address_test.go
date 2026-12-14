package k7tcp

import "testing"

func TestTCPAddressFormatsIPv4AndIPv6(t *testing.T) {
	tests := []struct {
		host string
		port int
		want string
	}{
		{host: "192.168.4.1", port: 8266, want: "192.168.4.1:8266"},
		{host: "2001:db8::1", port: 8266, want: "[2001:db8::1]:8266"},
	}
	for _, tt := range tests {
		if got := tcpAddress(tt.host, tt.port); got != tt.want {
			t.Errorf("tcpAddress(%q, %d) = %q, want %q", tt.host, tt.port, got, tt.want)
		}
	}
}
