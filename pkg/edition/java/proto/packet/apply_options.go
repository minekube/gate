package packet

import (
	"io"

	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/gate/proto"
)

// Connection option flags negotiated at the end of the login phase (26.4+).
// They are announced in ServerLoginSuccess and, mid-login, in ApplyOptions.
const (
	ConnectionOptionsNone        byte = 0
	ConnectionOptionsEncryption  byte = 1
	ConnectionOptionsCompression byte = 2
)

// IsEncryptionOption reports whether the options switch encryption on.
func IsEncryptionOption(options byte) bool { return options&ConnectionOptionsEncryption != 0 }

// IsCompressionOption reports whether the options switch compression on.
func IsCompressionOption(options byte) bool { return options&ConnectionOptionsCompression != 0 }

// ApplyOptions asks the peer to switch connection options on (26.4+,
// login clientbound 0x06). The peer answers with OptionsApplied in the old
// mode and only then uses the new mode, which is what lets vanilla turn
// encryption on after the session server has confirmed the login.
type ApplyOptions struct {
	Options byte
}

func (a *ApplyOptions) Encode(_ *proto.PacketContext, wr io.Writer) error {
	return util.WriteByte(wr, a.Options)
}

func (a *ApplyOptions) Decode(_ *proto.PacketContext, rd io.Reader) (err error) {
	a.Options, err = util.ReadByte(rd)
	return err
}

var _ proto.Packet = (*ApplyOptions)(nil)

// OptionsApplied is the peer's answer to ApplyOptions (26.4+, login
// serverbound 0x05). It is the last packet in the old mode and has no body.
type OptionsApplied struct{}

func (o *OptionsApplied) Encode(*proto.PacketContext, io.Writer) error { return nil }

func (o *OptionsApplied) Decode(*proto.PacketContext, io.Reader) error { return nil }

var _ proto.Packet = (*OptionsApplied)(nil)
