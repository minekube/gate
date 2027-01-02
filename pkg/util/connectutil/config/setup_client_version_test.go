package config

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.minekube.com/connect"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
)

type versionTestProxy struct{ lite bool }

func (versionTestProxy) HandleConn(net.Conn) {}
func (p versionTestProxy) Config() (c config.Config) {
	c.Lite.Enabled = p.lite
	return c
}

type versionTestProposal struct {
	connect.SessionProposal
	session *connect.Session
}

func (p versionTestProposal) Session() *connect.Session { return p.session }

// The names of the headers and that each is there only once are what the Connect plugin
// sends and the tunnel service reads.
func TestTunnelDialSendsVersion(t *testing.T) {
	for name, tt := range map[string]struct {
		handler ConnHandler
		want    []string
	}{
		"proxy":   {versionTestProxy{}, []string{version.MaximumVersion.LastName()}},
		"lite":    {versionTestProxy{lite: true}, nil},
		"unknown": {connHandlerFunc(func(net.Conn) {}), []string{version.MaximumVersion.LastName()}},
	} {
		t.Run(name, func(t *testing.T) {
			captured := make(chan http.Header, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured <- r.Header.Clone()
				http.Error(w, "test server rejects upgrade", http.StatusServiceUnavailable)
			}))
			defer srv.Close()

			ph := &proposalHandler{connHandler: tt.handler.HandleConn, isLite: isLite(tt.handler)}
			err := (&tunnelCreator{proposalHandler: ph}).handle(context.Background(), versionTestProposal{session: &connect.Session{
				Id:                "session",
				TunnelServiceAddr: "ws" + strings.TrimPrefix(srv.URL, "http"),
				Auth:              &connect.Authentication{Passthrough: true},
				Player:            &connect.Player{Addr: "127.0.0.1"},
			}})
			require.Error(t, err)

			header := <-captured
			require.Equal(t, []string{"gate"}, header.Values("Connect-Platform"))
			require.Len(t, header.Values("Connect-Version"), 1)
			require.Equal(t, tt.want, header.Values("Connect-MCVersion"))
		})
	}
}
