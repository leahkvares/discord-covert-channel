package common

// This file is the bit <-> feature mapping.
//
// Every covert message carries 4 bits, one per feature, most significant
// bit first:
//
//	bit 0 (8)  reply      it's a reply to Alice's previous covert message
//	bit 1 (4)  silent     it was sent with @silent
//	bit 2 (2)  no_embeds  it was sent with link embeds suppressed
//	bit 3 (1)  react      Alice reacted to it
//
// Alice walks Registry to decide how to send each message, and Bob walks the
// same Registry to read the bits back, so the order of Registry IS the wire
// format. Reorder it and both bots change together, but anything sent before
// the change won't decode anymore.
//
// The visible text of a message never carries any data. It's just filler.
//
// Detect is meant to run on a settled message, the way Bob gets it from a
// REST history fetch after Alice is done. By then the reaction (which Alice
// adds after sending) is already on the message.

import "github.com/bwmarrin/discordgo"

// BitsPerMsg is how many bits a single Discord message carries, one per entry
// in Registry. Two messages make one byte.
const BitsPerMsg = 4

// CovertMsgProperties is everything Alice needs to send one covert message:
// the filler text, plus which features to turn on.
type CovertMsgProperties struct {
	Text string // visible filler text; carries no payload

	Reply    bool // reply to Alice's previous covert message
	Silent   bool // set MessageFlagsSuppressNotifications ("@silent")
	NoEmbeds bool // set MessageFlagsSuppressEmbeds
	React    bool // attach a small image
}

// Feature ties one bit to one message property. Encode is Alice's half (turn
// the property on or off), Detect is Bob's half (is the property there?).
type Feature struct {
	Name   string
	Encode func(spec *CovertMsgProperties, bit bool)
	Detect func(m *discordgo.Message) bool
}

// Registry lists the features in bit order, MSB first. It must have exactly BitsPerMsg entries.
var Registry = []Feature{
	{
		Name:   "reply",
		Encode: func(p *CovertMsgProperties, bit bool) { p.Reply = bit },
		Detect: func(m *discordgo.Message) bool { return m.MessageReference != nil },
	},
	{
		Name:   "silent",
		Encode: func(p *CovertMsgProperties, bit bool) { p.Silent = bit },
		Detect: func(m *discordgo.Message) bool {
			return m.Flags&discordgo.MessageFlagsSuppressNotifications != 0
		},
	},
	{
		Name:   "no_embeds",
		Encode: func(p *CovertMsgProperties, bit bool) { p.NoEmbeds = bit },
		Detect: func(m *discordgo.Message) bool {
			return m.Flags&discordgo.MessageFlagsSuppressEmbeds != 0
		},
	},
	// Anyone in the channel can react to a message, so Bob doesn't trust this
	// Detect on its own. He swaps in his own check that the reaction is
	// actually Alice's (reactedByAlice in bob-receiver).
	{
		Name:   "react",
		Encode: func(p *CovertMsgProperties, bit bool) { p.React = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.Reactions) > 0 },
	},
}

// EncodeFeatures takes the 4 bits for one message plus its filler text, and
// returns the CovertMsgProperties Alice should send it with: one feature
// turned on for every bit that's set.
func EncodeFeatures(bits [BitsPerMsg]bool, text string) CovertMsgProperties {
	p := CovertMsgProperties{Text: text}
	for i, f := range Registry {
		f.Encode(&p, bits[i])
	}
	return p
}

// DecodeFeatures reads one message's bits back from its features. It's the
// mirror image of EncodeFeatures.
func DecodeFeatures(m *discordgo.Message) [BitsPerMsg]bool {
	var bits [BitsPerMsg]bool
	for i, f := range Registry {
		bits[i] = f.Detect(m)
	}
	return bits
}
