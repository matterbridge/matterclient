package matterclient

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestHTTP2TransportAndWSDialerHardening(t *testing.T) {
	c := New("user", "pass", "team", "chat.example.com", "")
	c.Timeout = 14
	c.SkipTLSVerify = true

	apiClient := c.newAPIv4Client(false)

	tt, ok := apiClient.HTTPClient.Transport.(*timedTransport)
	if !ok {
		t.Fatalf("expected *timedTransport, got %T", apiClient.HTTPClient.Transport)
	}

	tr, ok := tt.base.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport base, got %T", tt.base)
	}

	if !tr.ForceAttemptHTTP2 {
		t.Fatal("expected ForceAttemptHTTP2 to be enabled")
	}

	if tr.HTTP2 == nil || tr.HTTP2.SendPingTimeout != defaultH2SendPingTimeout || tr.HTTP2.PingTimeout != defaultH2PingTimeout {
		t.Fatalf("unexpected HTTP2 config: %#v", tr.HTTP2)
	}

	if tr.DialContext == nil {
		t.Fatal("expected custom DialContext with TCP keepalive")
	}

	wsDialer := c.wsDialer()
	if wsDialer.Proxy == nil {
		t.Fatal("expected WebSocket dialer Proxy to be configured")
	}

	if wsDialer.NetDialContext == nil {
		t.Fatal("expected WebSocket dialer NetDialContext with TCP keepalive")
	}

	if wsDialer.HandshakeTimeout != 14*time.Second {
		t.Fatalf("HandshakeTimeout = %s, want 14s", wsDialer.HandshakeTimeout)
	}

	if wsDialer.TLSClientConfig == nil || !wsDialer.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("expected SkipTLSVerify on WebSocket dialer")
	}

	if !slices.Equal(wsDialer.TLSClientConfig.NextProtos, []string{"http/1.1"}) {
		t.Fatalf("NextProtos = %v, want [http/1.1]", wsDialer.TLSClientConfig.NextProtos)
	}

	// Default Timeout == 0 preserves 45s WebSocket HandshakeTimeout.
	defaultClient := New("user", "pass", "team", "chat.example.com", "")
	if got := defaultClient.wsDialer().HandshakeTimeout; got != defaultWSHandshakeTime {
		t.Fatalf("default HandshakeTimeout = %s, want %s", got, defaultWSHandshakeTime)
	}
}
