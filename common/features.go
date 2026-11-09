package common

// features.go — the single source of truth for the bit <-> feature mapping.
//
// The mapping is defined ONCE, as an ordered list. Alice walks it in order to
// build an outgoing message; Bob walks the SAME list in the SAME order to read
// the bits back. Because both sides iterate one shared slice, the bit order can
// never silently disagree between the two bots.
//
// Bit order (MSB -> LSB), 7 features after dropping "link embed":
//   bit 0 (MSB)  user mention?
//   bit 1        role mention?
//   bit 2        attachment?
//   bit 3        is reply?
//   bit 4        edited?
//   bit 5        reaction?
//   bit 6 (LSB)  thread?
//
// Planned types (no code yet — placeholders):
//
//   type CovertMsgProperties struct { ... }
//       What Alice needs to assemble before sending: whether to add a mention,
//       attach a file, send as a reply, edit afterwards, react afterwards,
//       create a thread, plus the innocuous visible text ("lol", "ok", ...).
//
//   type Feature struct {
//       Name   string
//       Encode func(spec *CovertMsgProperties, bit bool)       // Alice: set the feature
//       Detect func(m *discordgo.Message) bool          // Bob: read the bit back
//   }
//
//   var Registry = []Feature{ ... 7 entries, in the bit order above ... }
//
// Detect operates on a SETTLED *discordgo.Message — the final state of the
// message after all edits/reactions/threads have been applied. In the primary
// "decode later" model (see protocol.go) Bob gets that settled object straight
// from a REST history fetch, so all 7 bits are readable from one object:
//     user mention -> .Mentions        role mention -> .MentionRoles
//     attachment   -> .Attachments     is reply     -> .MessageReference
//     edited       -> .EditedTimestamp reaction     -> .Reactions
//     thread       -> .Thread (or list threads)
// The same Detect functions also work for an optional live mode, where a
// settling window first lets a gateway message settle before decoding.

import "github.com/bwmarrin/discordgo"

const BitsPerMsg = 4

// CovertMsgProperties is everyhting Alice needs to assemble one covert message
type CovertMsgProperties struct {
	Text string // visible filler text; carries no payload

	Reply      bool // reply to Alice's previous covert message
	Silent     bool // set MessageFlagsSuppressNotifications ("@silent")
	NoEmbeds   bool // set MessageFlagsSuppressEmbeds
	Attachment bool // attach a small image
}

type Feature struct {
	Name   string
	Encode func(spec *CovertMsgProperties, bit bool)
	Detect func(m *discordgo.Message) bool
}

// list of all 7 features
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
	{
		Name:   "attachment",
		Encode: func(p *CovertMsgProperties, bit bool) { p.Attachment = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.Attachments) > 0 },
	},
}

// gets an array of 7 bits and a text of a message
// returns CovertMsgProperties of specs to be enabled
func EncodeFeatures(bits [BitsPerMsg]bool, text string) CovertMsgProperties {
	p := CovertMsgProperties{Text: text}
	for i, f := range Registry {
		f.Encode(&p, bits[i])
	}
	return p
}

// DecodeFeatures reads one message's bits back from its features.
func DecodeFeatures(m *discordgo.Message) [BitsPerMsg]bool {
	var bits [BitsPerMsg]bool
	for i, f := range Registry {
		bits[i] = f.Detect(m)
	}
	return bits
}

// NOTE: THIS IS A DIFFERENT WAY OF ADDING THE FEATURES TO A MESSAGE, NOT DOING THIS FOR NOW. POSSIBLY IN FUTURE SO THAT IT'S MORE DYNAMIC
// all of these funcs below will be called by alice when alice/sender wants to send the message and needs to add the features
// to that message

// func MentionUser(m string, user) {
// 	// do the actual thing that the function says
// 	// return success/fail
// }

// func MentionRole(message, role) {
// 	// return the id of the role to add to the discord message
// }

// func AttachAttachment(message, attachment) {
// 	// idk what this would return
// }

// func ReplyToMessage(message) {
// 	// do the actual thing that the function says
// 	// return success/fail
// }

// func EditMessage(message) {
// 	// do the actual thing that the function says
// 	// edit the message and add a space or something to make it edited
// 	// return success/fail
// }

// func ReactToMessage(message, reaction) {
// 	// do the actual thing that the function says
// 	// return success/fail
// }

// func StartThreadToMessage(message) {}
