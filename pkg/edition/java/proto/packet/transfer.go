package packet

import (
	"errors"
	"fmt"
	"io"
	"net"

	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/netutil"
)

type Transfer struct {
	Host string
	Port int
	// Properties are appended to the handshake host of the client's next
	// connection as query properties (26.4+). Empty for older clients.
	Properties map[string]string
}

// Addr formats the host and port into a net.Addr.
// If the host is empty, the second return value is false.
func (t *Transfer) Addr() (net.Addr, error) {
	if t.Host == "" {
		return nil, errors.New("host is empty in transfer packet")
	}
	return netutil.NewAddr(fmt.Sprintf("%s:%d", t.Host, t.Port), "tcp"), nil
}

func (t *Transfer) Encode(c *proto.PacketContext, wr io.Writer) error {
	if err := util.WriteString(wr, t.Host); err != nil {
		return err
	}
	if err := util.WriteVarInt(wr, t.Port); err != nil {
		return err
	}
	if c.Protocol.Lower(version.Minecraft_26_4) {
		return nil
	}
	if err := util.WriteVarInt(wr, len(t.Properties)); err != nil {
		return err
	}
	for key, value := range t.Properties {
		if err := util.WriteString(wr, key); err != nil {
			return err
		}
		if err := util.WriteString(wr, value); err != nil {
			return err
		}
	}
	return nil
}

func (t *Transfer) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	t.Host, err = util.ReadString(rd)
	if err != nil {
		return err
	}
	t.Port, err = util.ReadVarInt(rd)
	if err != nil {
		return err
	}
	t.Properties = nil
	if c.Protocol.Lower(version.Minecraft_26_4) {
		return nil
	}
	count, err := util.ReadVarInt(rd)
	if err != nil {
		return err
	}
	// Two strings take at least 2 bytes each, so a larger count cannot be
	// backed by the frame; reject it before allocating.
	if count < 0 || count > maxTransferProperties {
		return fmt.Errorf("bad transfer property count %d", count)
	}
	t.Properties = make(map[string]string, count)
	for i := 0; i < count; i++ {
		key, err := util.ReadString(rd)
		if err != nil {
			return err
		}
		value, err := util.ReadString(rd)
		if err != nil {
			return err
		}
		t.Properties[key] = value
	}
	return nil
}

// maxTransferProperties bounds the property map of a Transfer packet (26.4+).
const maxTransferProperties = 1024
