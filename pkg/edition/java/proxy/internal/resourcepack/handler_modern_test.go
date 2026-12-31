package resourcepack

import (
	"testing"

	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

type testPlayer struct{}

func (testPlayer) ID() uuid.UUID                          { return uuid.New() }
func (testPlayer) WritePacket(proto.Packet) error         { return nil }
func (testPlayer) BundleHandler() *BundleDelimiterHandler { return nil }
func (testPlayer) State() *state.Registry                 { return state.Play }
func (testPlayer) Protocol() proto.Protocol               { return version.Minecraft_1_20_3.Protocol }
func (testPlayer) BackendInFlight() proto.PacketWriter    { return nil }
func (testPlayer) Disconnect(component.Component)         {}

type inFlightPlayer struct {
	testPlayer
	backend *recordingWriter
}

func (p inFlightPlayer) BackendInFlight() proto.PacketWriter { return p.backend }

type recordingWriter struct {
	proto.PacketWriter
	packets []proto.Packet
}

func (w *recordingWriter) WritePacket(p proto.Packet) error {
	w.packets = append(w.packets, p)
	return nil
}

// The answer to a pack of the backend is forwarded here, so the caller must not
// forward it again: Paper kicks a player who answers twice.
func TestResourcePackResponseForBackendInFlightIsHandledOnce(t *testing.T) {
	player := inFlightPlayer{backend: &recordingWriter{}}
	h := newModernHandler(player, event.Nop)

	handled, err := h.OnResourcePackResponse(&ResponseBundle{
		ID:     uuid.New(),
		Status: packet.DeclinedResourcePackResponseStatus,
	})
	if err != nil {
		t.Fatalf("OnResourcePackResponse returned error: %v", err)
	}
	if len(player.backend.packets) != 1 {
		t.Fatalf("backend got %d answers, want 1", len(player.backend.packets))
	}
	if !handled {
		t.Fatal("the forwarded answer is reported as unhandled, so it would be forwarded twice")
	}
}

func TestModernHandlerIgnoresUntrackedResourcePackResponse(t *testing.T) {
	h := newModernHandler(testPlayer{}, event.Nop)

	handled, err := h.OnResourcePackResponse(&ResponseBundle{
		ID:     uuid.New(),
		Status: packet.SuccessfulResourcePackResponseStatus,
	})
	if err != nil {
		t.Fatalf("OnResourcePackResponse returned error: %v", err)
	}
	if handled {
		t.Fatal("OnResourcePackResponse handled untracked response")
	}
}

func TestIsOutstanding(t *testing.T) {
	for name, h := range map[string]Handler{
		"modern":    newModernHandler(testPlayer{}, event.Nop),
		"legacy117": newLegacy117Handler(testPlayer{}, event.Nop),
	} {
		t.Run(name, func(t *testing.T) {
			first := &Info{URL: "http://127.0.0.1/pack.zip"}
			second := &Info{URL: "http://127.0.0.1/pack.zip"}
			for _, pack := range []*Info{first, second} {
				if h.IsOutstanding(pack) {
					t.Fatal("a pack is outstanding before it is queued")
				}
				if err := h.QueueResourcePack(pack); err != nil {
					t.Fatal(err)
				}
			}
			for _, step := range []struct {
				status        packet.ResponseStatus
				first, second bool
			}{
				{packet.AcceptedResourcePackResponseStatus, true, true},
				{packet.SuccessfulResourcePackResponseStatus, false, true},
				{packet.AcceptedResourcePackResponseStatus, false, true},
				{packet.FailedDownloadResourcePackResponseStatus, false, false},
			} {
				if _, err := h.OnResourcePackResponse(&ResponseBundle{Status: step.status}); err != nil {
					t.Fatal(err)
				}
				if got := h.IsOutstanding(first); got != step.first {
					t.Fatalf("after status %v the first pack is outstanding: %v", step.status, got)
				}
				if got := h.IsOutstanding(second); got != step.second {
					t.Fatalf("after status %v the second pack is outstanding: %v", step.status, got)
				}
			}
		})
	}
}
