package common

/* 
this file will contain everything that we need to make a transmission, AKA start/end/synchronization and converting a transmission
from the bits (features) to the character those bits represent and then into a complete message of words
*/




// codec.go — the character <-> bits conversion. Pure logic, no Discord here,
// so it can be unit-tested in isolation (round-trip: char -> bits -> char).
//
// Design decisions (agreed):
//   - 7 bits per character. Standard ASCII is 0x00..0x7F, so 7 bits is exactly
//     enough and lets us drop the "link embed" feature.
//   - Bit order is MSB-first, matching the worked example:
//         user mention = bit 0 (most significant) ... thread = bit 6 (least).
//         0100 0001 = 0x41 = 'A'
//     (With "link embed" removed we now have 7 features for 7 bits; keep the
//      same high-to-low ordering.)
//
// Planned contents (no code yet — placeholders):
//   - ByteToBits(b byte) [7]bool   // MSB-first; panics/masks above 0x7F
//   - BitsToByte(bits [7]bool) byte
//   - A couple of helpers to turn a whole string into a slice of [7]bool
//     frames and back, used by Alice (encode) and Bob (decode).

/*
(For encoding)
Splits one character's byte into 7 bits (that will be used by Alice/sender to map to Discord message features).
*/
func ByteToBits(b byte) [7]bool {
	var bits [7]bool
	for i := 0; i < 7; i++ {
		bits[i] = (b>>uint(6-i))&1 == 1
	}
	return bits
}

/*
(For decoding)
Turns the 7 bits that Bob/receiver gets from a message's features into the equivalent character byte.
*/
func BitsToByte(bits [7]bool) byte {
	var b byte
	for i := 0; i < 7; i++ {
		if bits[i] {
			b |= 1 << uint(6-i)
		}
	}
	return b
}

/*
(For encoding)
Turns plaintext from sender into one 7-bit group per character to send.
*/
func StringToBits(s string) [][7]bool {
	out := make([][7]bool, len(s))
	for i := 0; i < len(s); i++ {
		out[i] = ByteToBits(s[i])
	}
	return out
}

/*
(For decoding)
Joins the 7-bit groups the receiver gets from messages into plaintext
*/
func BitsToString(bits [][7]bool) string {
	b := make([]byte, len(bits))
	for i, bb := range bits {
		b[i] = BitsToByte(bb)
	}
	return string(b)
}

func GenerateDiscordMessage() {
	// return an array of all the options alice needs to send a message. bot.go in alice loops over this array, 
	// adds each thing to the discord message (logic in alice includes whether the thing can be done on send or
	// message needs to be edited after send)
}

// protocol.go — framing: how Bob tells where a transmission starts and ends
// amid unrelated chatter, and how the two bots stay in sync.
//
// A single frame on the wire looks like this (each box = one Discord message
// carrying 7 hidden bits; the visible text is innocuous filler):
//
//     [ SYNC ][ SYNC ] [ payload char ][ char ]...[ char ] [ CHECKSUM ] [ END ]
//      \__ 2-byte __/   \_________ N payload bytes _______/   1 byte      1 byte
//          magic
//
// Why this shape:
//   - Payload text is printable ASCII (0x20..0x7E). The framing markers are
//     C0 control codes (0x01..0x03), so a marker can NEVER collide with a
//     real payload character — no escaping needed for text payloads.
//   - A 2-byte SYNC magic (not a single byte) makes an accidental start from
//     random/noise messages astronomically unlikely.
//   - END is a terminator, so transmissions are variable-length; Bob doesn't
//     need to know the length in advance.
//   - A whole-frame CHECKSUM is how we catch a dropped async event. Note we
//     have NO spare per-character parity bit: all 7 bits are spent on the
//     ASCII value, so integrity has to live at the frame level instead.
//
// Planned constants (no code yet — placeholders):
//   SYNC0 = 0x01 (SOH), SYNC1 = 0x02 (STX)   // start-of-transmission magic
//                                            // (decided: 2 bytes for now; can
//                                            //  add SYNC2 later if the channel
//                                            //  turns out noisy)
//   END   = 0x03 (ETX)                        // end-of-transmission
//   Checksum: CRC-8/SMBUS (poly 0x07, init 0x00, no reflection), computed over
//             the PAYLOAD bytes ONLY — not the SYNC magic and not END. Appended
//             as the single byte immediately before END. Bob recomputes it over
//             the bytes he decoded between SYNC and the checksum and compares.
//             (~10-line bitwise impl; no stdlib crc8. Compute cost is nil vs
//              the per-message Discord rate-limit latency.)
//   SettlingWindow = ~2-3s   // only used by the OPTIONAL live mode; the primary
//                            // decode-later path reads settled state and needs none
//
// DECODE MODE: batch / "send now, decode later" (primary).
//   Bob does NOT decode live. He waits until the transmission has fully settled
//   on Discord (all edits/reactions/threads applied), then fetches the messages'
//   FINAL state over the REST API (ChannelMessages) and decodes the whole frame
//   in one pass. Because the state is settled, every one of the 7 features is
//   readable straight off the fetched *discordgo.Message — no gateway events, no
//   per-message settling window, no race. (This is also what makes the SYNC/END
//   markers reliably detectable: their byte values 0x01/0x02/0x03 map onto the
//   async bits, which would be the hardest to catch live but are trivial once
//   settled.)
//
//   Batch decode is a pure function over an ordered (chronological) slice of
//   settled messages:
//     1. Fetch channel history (REST, newest-first, paginated 100/page) and
//        reverse to chronological order.
//     2. Scan for the 2-byte SYNC magic -> marks frame start.
//     3. Read decoded bytes until END.
//     4. Last payload byte is the checksum; verify it; emit the recovered
//        string (or flag a bad frame). Continue scanning for the next frame.
//
//   Requirements/assumptions: messages must still exist at decode time (don't
//   delete them); Bob's bot needs Read Message History. Trigger the sweep
//   manually (a "decode now" command) or from a light activity listener.
//
// OPTIONAL live mode (if real-time delivery is ever wanted): the SAME Detect
// functions run on a settled gateway message, with a per-message settling
// window to collect async follow-ups before decoding each character. Out of
// scope unless we decide we need it.
//
// Optional (only if we decide the channel should be reliable rather than
// fire-and-forget): a SYN/ACK handshake before the payload. That makes the
// channel bidirectional (Bob has to transmit too), so it's out of scope unless
// you want it.
