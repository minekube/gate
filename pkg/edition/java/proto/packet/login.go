package packet

import (
	"errors"
	"fmt"
	"io"

	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/crypto"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/errs"
	"go.minekube.com/gate/pkg/util/uuid"
)

type ServerLogin struct {
	Username  string
	PlayerKey crypto.IdentifiedKey // 1.19.3
	HolderID  uuid.UUID            // Used for key revision 2
}

var errEmptyUsername = errs.NewSilentErr("empty username")

const maxUsernameLen = 16

func (s *ServerLogin) Encode(c *proto.PacketContext, wr io.Writer) error {
	if s.Username == "" {
		return errors.New("username not specified")
	}
	err := util.WriteString(wr, s.Username)
	if err != nil {
		return err
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		if c.Protocol.Lower(version.Minecraft_1_19_3) {
			err = util.WriteBool(wr, s.PlayerKey != nil)
			if err != nil {
				return err
			}
			if s.PlayerKey != nil {
				err = crypto.WritePlayerKey(wr, s.PlayerKey)
				if err != nil {
					return err
				}
			}
		}

		if c.Protocol.GreaterEqual(version.Minecraft_1_20_2) {
			err = util.WriteUUID(wr, s.HolderID)
			if err != nil {
				return err
			}
			return nil
		}

		if c.Protocol.GreaterEqual(version.Minecraft_1_19_1) {
			okPlayerKey := s.PlayerKey != nil && s.PlayerKey.SignatureHolder() != uuid.Nil
			ok := okPlayerKey || s.HolderID != uuid.Nil
			err = util.WriteBool(wr, ok)
			if err != nil {
				return err
			}
			if ok {
				var id uuid.UUID
				if okPlayerKey {
					id = s.PlayerKey.SignatureHolder()
				} else {
					id = s.HolderID
				}
				err = util.WriteUUID(wr, id)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *ServerLogin) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	s.Username, err = util.ReadStringMax(rd, maxUsernameLen)
	if len(s.Username) == 0 {
		return errEmptyUsername
	}

	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		if c.Protocol.GreaterEqual(version.Minecraft_1_19_3) {
			s.PlayerKey = nil
		} else {
			ok, err := util.ReadBool(rd)
			if err != nil {
				return err
			}
			if ok {
				s.PlayerKey, err = crypto.ReadPlayerKey(c.Protocol, rd)
				if err != nil {
					return err
				}
			} else {
				s.PlayerKey = nil
			}
		}

		if c.Protocol.GreaterEqual(version.Minecraft_1_20_2) {
			s.HolderID, err = util.ReadUUID(rd)
			if err != nil {
				return err
			}
			return
		}

		if c.Protocol.GreaterEqual(version.Minecraft_1_19_1) {
			ok, err := util.ReadBool(rd)
			if err != nil {
				return err
			}
			if ok {
				s.HolderID, err = util.ReadUUID(rd)
				if err != nil {
					return err
				}
			}
		}
	} else {
		s.PlayerKey = nil
	}
	return
}

type EncryptionResponse struct {
	SharedSecret []byte
	VerifyToken  []byte
	Salt         *int64 // 1.19+
	// PublicKey and Signature replace the RSA shared secret and verify token in
	// 26.4: the client's X.509 encoded X25519 public key and its 32 byte HMAC
	// over the key exchange (see crypto.SessionKeys.IntegrityDigest).
	PublicKey []byte // 26.4+
	Signature []byte // 26.4+
}

// sessionSignatureLen is the fixed length of the 26.4 key exchange HMAC.
const sessionSignatureLen = 32

// maxSessionPublicKeyBytes bounds the X.509 encoded X25519 public key a client
// may send (the encoding is 44 bytes; 384 is vanilla's own read bound).
const maxSessionPublicKeyBytes = 384

// maxLoginEncryptionBytes bounds the byte arrays of the login handshake
// encryption packets. The server's DER encoded public key and the RSA
// ciphertexts of the shared secret and the verify token all grow with the login
// key size, so the bound has to cover the largest key Gate can be configured to
// generate (config.MaxPrivateKeyBits, 8192 bits -> 1024 byte RSA ciphertext).
// It used to be 128/256 bytes, i.e. exactly one 1024 bit RSA block, which
// silently pinned the login key to 1024 bits and made a larger
// auth.privateKeyBits unusable. login_key_size_test.go asserts the coverage.
const maxLoginEncryptionBytes = 1024

func (e *EncryptionResponse) Encode(c *proto.PacketContext, wr io.Writer) error {
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		// 26.4: the client's X25519 public key followed by its fixed-size HMAC.
		if err := util.WriteBytes(wr, e.PublicKey); err != nil {
			return err
		}
		return util.WriteRawBytes(wr, e.Signature)
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_8) {
		err := util.WriteBytes(wr, e.SharedSecret)
		if err != nil {
			return err
		}
		if c.Protocol.GreaterEqual(version.Minecraft_1_19) && c.Protocol.Lower(version.Minecraft_1_19_3) {
			err = util.WriteBool(wr, e.Salt == nil) // yes, write true if no salt
			if err != nil {
				return err
			}
			if e.Salt != nil {
				err = util.WriteInt64(wr, *e.Salt)
				if err != nil {
					return err
				}
			}
		}
		return util.WriteBytes(wr, e.VerifyToken)
	} else {
		err := util.WriteBytes17(wr, e.SharedSecret, false)
		if err != nil {
			return err
		}
		return util.WriteBytes17(wr, e.VerifyToken, false)
	}
}

func (e *EncryptionResponse) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		e.PublicKey, err = util.ReadBytesLen(rd, maxSessionPublicKeyBytes)
		if err != nil {
			return err
		}
		e.Signature = make([]byte, sessionSignatureLen)
		_, err = io.ReadFull(rd, e.Signature)
		return err
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_8) {
		e.SharedSecret, err = util.ReadBytesLen(rd, maxLoginEncryptionBytes)
		if err != nil {
			return
		}

		if c.Protocol.GreaterEqual(version.Minecraft_1_19) && c.Protocol.Lower(version.Minecraft_1_19_3) {
			var ok bool
			ok, err = util.ReadBool(rd)
			if err != nil {
				return err
			}
			if !ok { // yes, bool must be false
				salt, err := util.ReadInt64(rd)
				if err != nil {
					return err
				}
				e.Salt = &salt
			}
		}

		e.VerifyToken, err = util.ReadBytesLen(rd, maxLoginEncryptionBytes)
		if err != nil {
			return
		}

	} else {
		e.SharedSecret, err = util.ReadBytes17(rd)
		if err != nil {
			return
		}
		e.VerifyToken, err = util.ReadBytes17(rd)
	}
	return
}

type LoginPluginResponse struct {
	ID      int
	Success bool
	Data    []byte
}

func (l *LoginPluginResponse) Encode(_ *proto.PacketContext, wr io.Writer) (err error) {
	err = util.WriteVarInt(wr, l.ID)
	if err != nil {
		return err
	}
	err = util.WriteBool(wr, l.Success)
	if err != nil {
		return err
	}
	return util.WriteRawBytes(wr, l.Data)
}

func (l *LoginPluginResponse) Decode(_ *proto.PacketContext, rd io.Reader) (err error) {
	l.ID, err = util.ReadVarInt(rd)
	if err != nil {
		return err
	}
	l.Success, err = util.ReadBool(rd)
	if err != nil {
		return err
	}
	l.Data, err = util.ReadRawBytes(rd)
	if errors.Is(err, io.EOF) {
		// Ignore if we couldn't read data
		return nil
	}
	return
}

type EncryptionRequest struct {
	ServerID    string
	PublicKey   []byte
	VerifyToken []byte
	// Salt is the 26.4 key exchange salt the server id HMAC and the key
	// derivation are bound to.
	Salt                int64 // 26.4+
	DisableAuthenticate bool
}

func (e *EncryptionRequest) Encode(c *proto.PacketContext, wr io.Writer) error {
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		// 26.4: X25519 key exchange. The request carries the salt, the server id
		// the client mixes into its key derivation and the server's X.509 encoded
		// X25519 public key. There is no verify token anymore - the client proves
		// the exchange with the HMAC signature of its EncryptionResponse.
		if err := util.WriteInt64(wr, e.Salt); err != nil {
			return err
		}
		if err := util.WriteString(wr, e.ServerID); err != nil {
			return err
		}
		if err := util.WriteBytes(wr, e.PublicKey); err != nil {
			return err
		}
		return util.WriteBool(wr, !e.DisableAuthenticate)
	}
	err := util.WriteString(wr, e.ServerID)
	if err != nil {
		return err
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_8) {
		err = util.WriteBytes(wr, e.PublicKey)
		if err != nil {
			return err
		}
		err = util.WriteBytes(wr, e.VerifyToken)
		if err != nil {
			return err
		}
		if c.Protocol.GreaterEqual(version.Minecraft_1_20_5) {
			return util.WriteBool(wr, !e.DisableAuthenticate)
		}
		return nil
	} else {
		err = util.WriteBytes17(wr, e.PublicKey, false)
		if err != nil {
			return err
		}
		return util.WriteBytes17(wr, e.VerifyToken, false)
	}
}

func (e *EncryptionRequest) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		e.Salt, err = util.ReadInt64(rd)
		if err != nil {
			return err
		}
		e.ServerID, err = util.ReadStringMax(rd, 20)
		if err != nil {
			return err
		}
		e.PublicKey, err = util.ReadBytesLen(rd, maxSessionPublicKeyBytes)
		if err != nil {
			return err
		}
		shouldAuthenticate, err := util.ReadBool(rd)
		if err != nil {
			return err
		}
		e.DisableAuthenticate = !shouldAuthenticate
		return nil
	}
	e.ServerID, err = util.ReadStringMax(rd, 20)
	if err != nil {
		return err
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_8) {
		e.PublicKey, err = util.ReadBytesLen(rd, maxLoginEncryptionBytes)
		if err != nil {
			return err
		}
		e.VerifyToken, err = util.ReadBytesLen(rd, 16)
		if err != nil {
			return err
		}
		if c.Protocol.GreaterEqual(version.Minecraft_1_20_5) {
			shouldAuthenticate, err := util.ReadBool(rd)
			if err != nil {
				return err
			}
			e.DisableAuthenticate = !shouldAuthenticate
		}
		return nil
	} else {
		e.PublicKey, err = util.ReadBytes17(rd)
		if err != nil {
			return err
		}
		e.VerifyToken, err = util.ReadBytes17(rd)
		return err
	}
}

type ServerLoginSuccess struct {
	UUID       uuid.UUID
	Username   string
	Properties []profile.Property // 1.19+
	SessionID  uuid.UUID          // 26.2+
	// Options are the connection options to switch on once the login is
	// acknowledged (26.4+, see ConnectionOptions).
	Options byte
}

const serverLoginSuccessStrictErrorHandling = true

func (s *ServerLoginSuccess) Encode(c *proto.PacketContext, wr io.Writer) (err error) {
	if s.Username == "" {
		return fmt.Errorf("no username specified")
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		err = util.WriteUUID(wr, s.UUID)
	} else if c.Protocol.GreaterEqual(version.Minecraft_1_16) {
		err = util.WriteUUID(wr, s.UUID)
	} else if c.Protocol.GreaterEqual(version.Minecraft_1_7_6) {
		err = util.WriteString(wr, s.UUID.String())
	} else {
		err = util.WriteString(wr, s.UUID.Undashed())
	}
	if err != nil {
		return err
	}
	err = util.WriteString(wr, s.Username)
	if err != nil {
		return err
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		err = util.WriteProperties(wr, s.Properties)
		if err != nil {
			return err
		}
	}
	if c.Protocol == version.Minecraft_1_20_5.Protocol || c.Protocol == version.Minecraft_1_21.Protocol {
		err = util.WriteBool(wr, serverLoginSuccessStrictErrorHandling)
		if err != nil {
			return err
		}
	}
	if c.Protocol.GreaterEqual(version.Minecraft_26_2) {
		err = util.WriteUUID(wr, s.SessionID)
		if err != nil {
			return err
		}
	}
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		err = util.WriteByte(wr, s.Options)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ServerLoginSuccess) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		s.UUID, err = util.ReadUUID(rd)
	} else if c.Protocol.GreaterEqual(version.Minecraft_1_16) {
		s.UUID, err = util.ReadUUIDIntArray(rd)
	} else {
		var uuidString string
		if c.Protocol.GreaterEqual(version.Minecraft_1_7_6) {
			uuidString, err = util.ReadStringMax(rd, 36)
		} else {
			uuidString, err = util.ReadStringMax(rd, 32)
		}
		if err != nil {
			return
		}
		s.UUID, err = uuid.Parse(uuidString)
		if err != nil {
			return fmt.Errorf("error parsing uuid: %v", err)
		}
	}
	if err != nil {
		return
	}
	s.Username, err = util.ReadStringMax(rd, maxUsernameLen)
	if err != nil {
		return
	}
	if c.Protocol.GreaterEqual(version.Minecraft_1_19) {
		s.Properties, err = util.ReadProperties(rd)
		if err != nil {
			return
		}
	}
	if c.Protocol == version.Minecraft_1_20_5.Protocol || c.Protocol == version.Minecraft_1_21.Protocol {
		_, err = util.ReadBool(rd)
		if err != nil {
			return
		}
	}
	if c.Protocol.GreaterEqual(version.Minecraft_26_2) {
		s.SessionID, err = util.ReadUUID(rd)
		if err != nil {
			return
		}
	}
	if c.Protocol.GreaterEqual(version.Minecraft_26_4) {
		s.Options, err = util.ReadByte(rd)
	}
	return
}

type SetCompression struct {
	Threshold int
}

func (s *SetCompression) Encode(c *proto.PacketContext, wr io.Writer) error {
	return util.WriteVarInt(wr, s.Threshold)
}

func (s *SetCompression) Decode(c *proto.PacketContext, rd io.Reader) (err error) {
	s.Threshold, err = util.ReadVarInt(rd)
	return
}

type LoginPluginMessage struct {
	ID      int
	Channel string
	Data    []byte
}

func (l *LoginPluginMessage) Encode(_ *proto.PacketContext, wr io.Writer) error {
	w := util.PanicWriter(wr)
	w.VarInt(l.ID)
	w.String(l.Channel)
	// Data is the remaining bytes in the packet (not length-prefixed),
	// same format as LoginPluginResponse.Data.
	return util.WriteRawBytes(wr, l.Data)
}

func (l *LoginPluginMessage) Decode(_ *proto.PacketContext, rd io.Reader) (err error) {
	r := util.PanicReader(rd)
	r.VarInt(&l.ID)
	r.String(&l.Channel)
	// Data is the remaining bytes in the packet (not length-prefixed),
	// same format as LoginPluginResponse.Data.
	l.Data, err = util.ReadRawBytes(rd)
	if errors.Is(err, io.EOF) {
		// Ignore if we couldn't read data
		return nil
	}
	return
}

type LoginAcknowledged struct{}

func (l *LoginAcknowledged) Encode(_ *proto.PacketContext, wr io.Writer) error {
	return nil
}
func (l *LoginAcknowledged) Decode(_ *proto.PacketContext, rd io.Reader) (err error) {
	return nil
}

var (
	_ proto.Packet = (*ServerLogin)(nil)
	_ proto.Packet = (*ServerLoginSuccess)(nil)
	_ proto.Packet = (*LoginPluginMessage)(nil)
	_ proto.Packet = (*LoginPluginResponse)(nil)
	_ proto.Packet = (*EncryptionRequest)(nil)
	_ proto.Packet = (*EncryptionResponse)(nil)
	_ proto.Packet = (*SetCompression)(nil)
	_ proto.Packet = (*LoginAcknowledged)(nil)
)
