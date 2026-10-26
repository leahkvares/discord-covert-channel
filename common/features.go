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

const BitsPerChar = 7

// CovertMsgProperties is everyhting Alice needs to assemble one covert message
type CovertMsgProperties struct {
	Text 		string // just text, no payload

	Mention 	bool 
	MentionRole bool
	Attachment	bool
	Reply		bool
	Edit 		bool
	React 		bool
	Thread		bool
}

type Feature struct {
	Name	string 
	Encode func(spec *CovertMsgProperties, bit bool)
	Detect func(m *discordgo.Message) bool
}

// list of all 7 features
var Registry = []Feature{
	{
		Name:   "user_mention",
		Encode: func(s *CovertMsgProperties, bit bool) { s.Mention = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.Mentions) > 0 },
	},
	{
		Name:   "role_mention",
		Encode: func(s *CovertMsgProperties, bit bool) { s.MentionRole = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.MentionRoles) > 0 },
	},
	{
		Name:   "attachment",
		Encode: func(s *CovertMsgProperties, bit bool) { s.Attachment = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.Attachments) > 0 },
	},
	{
		Name:   "reply",
		Encode: func(s *CovertMsgProperties, bit bool) { s.Reply = bit },
		Detect: func(m *discordgo.Message) bool { return m.MessageReference != nil },
	},
	{
		Name:   "edited",
		Encode: func(s *CovertMsgProperties, bit bool) { s.Edit = bit },
		Detect: func(m *discordgo.Message) bool { return m.EditedTimestamp != nil },
	},
	{
		Name:   "reaction",
		Encode: func(s *CovertMsgProperties, bit bool) { s.React = bit },
		Detect: func(m *discordgo.Message) bool { return len(m.Reactions) > 0 },
	},
	{
		Name:   "thread",
		Encode: func(s *CovertMsgProperties, bit bool) { s.Thread = bit },
		Detect: func(m *discordgo.Message) bool { return m.Thread != nil },
	},
}

// gets an array of 7 bits and a text of a message
// returns CovertMsgProperties of specs to be enabled
func EncodeFeatures(bits [BitsPerChar]bool, text string) CovertMsgProperties {
	spec := CovertMsgProperties{Text: text} // declare an object
	// parces over Registry to get a filed and 
	// enables it based on the bit in the array
	for i, f := range Registry {
		f.Encode(&spec, bits[i])
	}
	return spec
}

// opposite of EncodeFeatures
// retuns an array of bits decoded based on the features
func DecodeFeatures(m *discordgo.Message) [BitsPerChar]bool {
	var bits [BitsPerChar]bool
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