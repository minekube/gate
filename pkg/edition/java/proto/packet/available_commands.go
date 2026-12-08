package packet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/gammazero/deque"
	"go.minekube.com/brigodier"

	"go.minekube.com/gate/pkg/edition/java/proto/packet/brigadier"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

const (
	NodeTypeRoot     byte = 0x00
	NodeTypeLiteral  byte = 0x01
	NodeTypeArgument byte = 0x02

	FlagNodeType       byte = 0x03
	FlagExecutable     byte = 0x04
	FlagIsRedirect     byte = 0x08
	FlagHasSuggestions byte = 0x10
	FlagIsRestricted   byte = 0x20
)

var PlaceholderCommand = brigodier.CommandFunc(func(c *brigodier.CommandContext) error { return nil })

// placeholderRequirement is a placeholder requirement function for restricted commands
var placeholderRequirement = brigodier.RequireFn(func(context.Context) bool { return true })

type AvailableCommands struct {
	RootNode *brigodier.RootCommandNode

	// Raw is the command tree body exactly as the backend sent it. It is only set
	// when the tree could not be decoded (see DecodeErr), and the packet is then
	// forwarded to the client verbatim instead of being re-encoded.
	//
	// A proxy hop does not need to understand a command tree to forward it: Gate
	// only parses it to inject proxy commands (announceProxyCommands) and to fire
	// PlayerAvailableCommandsEvent. A modded backend may name argument types that
	// are not in the vanilla table (Forge and CrossStitch-style mods register
	// their own), and a tree Gate cannot parse can also be one whose layout
	// desyncs our codecs. Neither is a reason to tear the player's session down,
	// which is what closing the backend connection does.
	Raw []byte
	// DecodeErr reports why the tree stayed undecoded. It is nil when RootNode is
	// set.
	DecodeErr error
}

var _ proto.Packet = (*AvailableCommands)(nil)

func (a *AvailableCommands) Encode(c *proto.PacketContext, wr io.Writer) (err error) {
	if a.Raw != nil {
		// Undecoded tree: hand the client the bytes the backend produced.
		_, err = wr.Write(a.Raw)
		return err
	}
	if a.RootNode == nil {
		return errors.New("available commands packet has neither a decoded root node nor raw bytes")
	}

	// Assign all the children an index.
	var childrenQueue deque.Deque[brigodier.CommandNode]
	childrenQueue.PushFront(a.RootNode)
	idMappings := map[brigodier.CommandNode]int{}
	var ordered []brigodier.CommandNode // nodes order, since Go map is unordered
	for childrenQueue.Len() != 0 {
		child := childrenQueue.PopFront()
		if _, ok := idMappings[child]; !ok {
			idMappings[child] = len(idMappings)
			ordered = append(ordered, child)
			child.ChildrenOrdered().Range(func(_ string, grantChild brigodier.CommandNode) bool {
				childrenQueue.PushBack(grantChild)
				return true
			})
			if child.Redirect() != nil {
				childrenQueue.PushBack(child.Redirect())
			}
		}
	}

	// Now serialize the children.
	err = util.WriteVarInt(wr, len(idMappings))
	if err != nil {
		return err
	}
	for _, child := range ordered {
		err = encodeNode(wr, c.Protocol, child, idMappings)
		if err != nil {
			return err
		}
	}
	return util.WriteVarInt(wr, idMappings[a.RootNode])
}

func encodeNode(wr io.Writer, protocol proto.Protocol, node brigodier.CommandNode, idMappings map[brigodier.CommandNode]int) error {
	var flags byte
	if node.Redirect() != nil {
		flags |= FlagIsRedirect
	}
	if node.Command() != nil {
		flags |= FlagExecutable
	}
	if node.Requirement() != nil {
		flags |= FlagIsRestricted
	}

	switch n := node.(type) {
	case *brigodier.LiteralCommandNode:
		flags |= NodeTypeLiteral
	case *brigodier.ArgumentCommandNode:
		flags |= NodeTypeArgument
		if n.CustomSuggestions() != nil {
			flags |= FlagHasSuggestions
		}
	case *brigodier.RootCommandNode:
	default:
		return fmt.Errorf("unknown node type %T", node)
	}

	err := util.WriteByte(wr, flags)
	if err != nil {
		return err
	}
	err = util.WriteVarInt(wr, len(node.Children()))
	if err != nil {
		return err
	}
	node.ChildrenOrdered().Range(func(_ string, child brigodier.CommandNode) bool {
		err = util.WriteVarInt(wr, idMappings[child])
		return err == nil
	})
	if err != nil {
		return err
	}
	if node.Redirect() != nil {
		err = util.WriteVarInt(wr, idMappings[node.Redirect()])
		if err != nil {
			return err
		}
	}

	switch n := node.(type) {
	case *brigodier.ArgumentCommandNode:
		err = util.WriteString(wr, node.Name())
		if err != nil {
			return err
		}
		err = brigadier.Encode(wr, n.Type(), protocol)
		if err != nil {
			return err
		}

		if provider := n.CustomSuggestions(); provider != nil {
			p, ok := provider.(*protocolSuggestionProvider)
			if !ok {
				p = askServerSuggestionProvider
			}
			if err = p.write(wr, protocol); err != nil {
				return err
			}
		}
	case *brigodier.LiteralCommandNode:
		err = util.WriteString(wr, node.Name())
		if err != nil {
			return err
		}
	}

	return nil
}

// Decode decodes the backend's command tree. A tree this proxy cannot parse is
// not fatal: the raw bytes are kept in Raw so the packet can be forwarded to the
// client untouched (Encode writes them verbatim), and DecodeErr records why the
// tree stayed undecoded.
func (a *AvailableCommands) Decode(c *proto.PacketContext, rd io.Reader) error {
	// The frame payload is already buffered in memory by the decoder, so buffering
	// it here costs one bounded copy and lets an undecodable tree be forwarded
	// without losing the bytes a partial decode would have consumed.
	body, err := io.ReadAll(rd)
	if err != nil {
		return err
	}
	if err = a.decodeTree(c.Protocol, bytes.NewReader(body)); err != nil {
		a.RootNode = nil
		a.Raw = body
		a.DecodeErr = err
	}
	return nil
}

func (a *AvailableCommands) decodeTree(protocol proto.Protocol, rd io.Reader) error {
	commands, err := util.ReadVarInt(rd)
	if err != nil {
		return err
	}
	wireNodes := make([]*WireNode, 0, min(commands, util.MaxPreAllocSize))
	for i := 0; i < commands; i++ {
		wn := &WireNode{IDx: i}
		if err = wn.decode(rd, protocol); err != nil {
			return err
		}
		wireNodes = append(wireNodes, wn)
	}

	var ok bool
	queue := append([]*WireNode{}, wireNodes...) // copy
	// Iterate over the deserialized nodes and attempt to form a graph.
	// We also resolve any cycles that exist.
	for len(queue) != 0 {
		var cycling bool

		for i := 0; i < len(queue); {
			node := queue[i]
			ok, err = node.toNodes(wireNodes)
			if err != nil {
				return err
			}
			if ok {
				cycling = true
				queue = removeWN(queue, i)
				// don't increment i since removing element at i
				// makes i now point to the next element
				continue
			}
			i++
		}

		if !cycling {
			// Uh-oh. We can't cycle. This is bad.
			return errors.New("stopped cycling; the root node can't be built")
		}
	}

	rootIDx, err := util.ReadVarInt(rd)
	if err != nil {
		return err
	}
	if rootIDx < 0 || rootIDx >= len(wireNodes) {
		return fmt.Errorf("rootIDx points to non-existent index %d (max=%d)", rootIDx, len(wireNodes))
	}
	built := wireNodes[rootIDx].Built
	a.RootNode, ok = built.(*brigodier.RootCommandNode)
	if !ok {
		return fmt.Errorf("built node type is not *RootCommandNode (%T)", built)
	}
	return nil
}

// remove element from slice: order is not important
func removeWN(s []*WireNode, i int) []*WireNode {
	s[len(s)-1], s[i] = s[i], s[len(s)-1]
	return s[:len(s)-1]
}

type WireNode struct {
	IDx        int
	Flags      byte
	Children   []int
	RedirectTo int
	Args       brigodier.NodeBuilder // nil-able
	Built      brigodier.CommandNode
	Validated  bool
}

func (w *WireNode) decode(rd io.Reader, protocol proto.Protocol) (err error) {
	w.Flags, err = util.ReadByte(rd)
	if err != nil {
		return err
	}
	w.Children, err = util.ReadIntArray(rd)
	if err != nil {
		return err
	}

	w.RedirectTo = -1
	if w.Flags&FlagIsRedirect > 0 {
		w.RedirectTo, err = util.ReadVarInt(rd)
		if err != nil {
			return err
		}
	}

	switch t := w.Flags & FlagNodeType; t {
	case NodeTypeRoot:
	case NodeTypeLiteral:
		literal, err := util.ReadString(rd)
		if err != nil {
			return err
		}
		w.Args = brigodier.Literal(literal).NodeBuilder()
	case NodeTypeArgument:
		name, err := util.ReadString(rd)
		if err != nil {
			return err
		}
		argType, err := brigadier.Decode(rd, protocol)
		if err != nil {
			return err
		}
		argBuilder := brigodier.Argument(name, argType)
		if w.Flags&FlagHasSuggestions != 0 {
			provider, err := readProtocolSuggestionProvider(rd, protocol)
			if err != nil {
				return err
			}
			argBuilder.Suggests(provider)
		}
		w.Args = argBuilder.NodeBuilder()
	default:
		return fmt.Errorf("unknown node type %d", t)
	}
	return nil
}

func (w *WireNode) toNodes(wireNodes []*WireNode) (bool, error) {
	if !w.Validated {
		if err := w.validate(wireNodes); err != nil {
			return false, err
		}
	}

	if w.Built == nil {
		nodeType := w.Flags & FlagNodeType
		if nodeType == NodeTypeRoot {
			w.Built = &brigodier.RootCommandNode{}
		} else {
			if w.Args == nil {
				return false, errors.New("non-root node without args builder")
			}

			// Add any redirects
			if w.RedirectTo != -1 {
				redirect := wireNodes[w.RedirectTo]
				if redirect.Built != nil {
					w.Args.Redirect(redirect.Built)
				} else {
					// Redirect node does not yet exist
					return false, nil
				}
			}

			// If executable, add an empty command
			if w.Flags&FlagExecutable != 0 {
				w.Args.Executes(PlaceholderCommand)
			}

			// If restricted, handle the restriction flag
			// Note: The Go brigodier library may not have a requirement system,
			// so this is a placeholder for future implementation
			if w.Flags&FlagIsRestricted != 0 {
				w.Args.Requires(placeholderRequirement)
			}

			w.Built = w.Args.Build()
		}
	}

	for _, child := range w.Children {
		if wireNodes[child].Built == nil {
			// The child is not yet decoded. The node can't be built now.
			return false, nil
		}
	}

	// Associate children with nodes
	for _, child := range w.Children {
		childNode := wireNodes[child].Built
		if _, ok := childNode.(*brigodier.RootCommandNode); !ok {
			w.Built.AddChild(childNode)
		}
	}

	return true, nil
}

func (w *WireNode) validate(wireNodes []*WireNode) error {
	// Ensure all children exist.
	// Note that we delay checking if the node has been built yet;
	// that needs to come after this node is built.
	for _, child := range w.Children {
		if child < 0 || child >= len(wireNodes) {
			return fmt.Errorf("node points to non-existent index %d (max=%d)", child, len(wireNodes))
		}
	}
	if w.RedirectTo != -1 {
		if w.RedirectTo < 0 || w.RedirectTo >= len(wireNodes) {
			return fmt.Errorf("redirect node points to non-existent index %d", w.RedirectTo)
		}
	}
	w.Validated = true
	return nil
}

// protocolSuggestionProvider is a placeholder brigodier.SuggestionProvider
// used internally to preserve the suggestion provider name (and, for
// minecraft:literal since 26.4, its suggested values).
type protocolSuggestionProvider struct {
	name     string
	literals []string
}

var askServerSuggestionProvider = &protocolSuggestionProvider{name: "minecraft:ask_server"}

const literalSuggestionProvider = "minecraft:literal"

// suggestionProviderTypes26_4 are the minecraft:command_suggestion_type
// registry ids of 26.4: since then the provider is a VarInt id instead of a
// name, and minecraft:literal carries its own suggested values.
var suggestionProviderTypes26_4 = []string{
	"minecraft:ask_server",
	"minecraft:available_sounds",
	"minecraft:summonable_entities",
	"minecraft:post_effects",
	literalSuggestionProvider,
}

// readProtocolSuggestionProvider reads the suggestion provider of an argument
// node in the protocol's form.
func readProtocolSuggestionProvider(rd io.Reader, protocol proto.Protocol) (*protocolSuggestionProvider, error) {
	if protocol.Lower(version.Minecraft_26_4) {
		name, err := util.ReadString(rd)
		if err != nil {
			return nil, err
		}
		return &protocolSuggestionProvider{name: name}, nil
	}
	id, err := util.ReadVarInt(rd)
	if err != nil {
		return nil, err
	}
	if id < 0 || id >= len(suggestionProviderTypes26_4) {
		return nil, fmt.Errorf("unknown suggestion provider type %d", id)
	}
	name := suggestionProviderTypes26_4[id]
	if name != literalSuggestionProvider {
		return &protocolSuggestionProvider{name: name}, nil
	}
	count, err := util.ReadVarInt(rd)
	if err != nil {
		return nil, err
	}
	if count < 0 || count > maxLiteralSuggestions {
		return nil, fmt.Errorf("bad literal suggestion count %d", count)
	}
	literals := make([]string, 0, count)
	for i := 0; i < count; i++ {
		literal, err := util.ReadString(rd)
		if err != nil {
			return nil, err
		}
		literals = append(literals, literal)
	}
	return &protocolSuggestionProvider{name: name, literals: literals}, nil
}

// maxLiteralSuggestions bounds the literal list of one suggestion provider.
const maxLiteralSuggestions = 1024

// write writes the suggestion provider in the protocol's form. A literal
// provider is unknown before 26.4, where the client asks the server instead.
func (p *protocolSuggestionProvider) write(wr io.Writer, protocol proto.Protocol) error {
	if protocol.Lower(version.Minecraft_26_4) {
		name := p.name
		if name == literalSuggestionProvider {
			name = askServerSuggestionProvider.name
		}
		return util.WriteString(wr, name)
	}
	id := slices.Index(suggestionProviderTypes26_4, p.name)
	if id == -1 {
		id = slices.Index(suggestionProviderTypes26_4, askServerSuggestionProvider.name)
	}
	if err := util.WriteVarInt(wr, id); err != nil {
		return err
	}
	if suggestionProviderTypes26_4[id] != literalSuggestionProvider {
		return nil
	}
	if err := util.WriteVarInt(wr, len(p.literals)); err != nil {
		return err
	}
	for _, literal := range p.literals {
		if err := util.WriteString(wr, literal); err != nil {
			return err
		}
	}
	return nil
}

var _ brigodier.SuggestionProvider = (*protocolSuggestionProvider)(nil)

func (p *protocolSuggestionProvider) Suggestions(
	_ *brigodier.CommandContext,
	b *brigodier.SuggestionsBuilder,
) *brigodier.Suggestions {
	return b.Build()
}
