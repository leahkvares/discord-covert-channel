package common

import "fmt"

// A transmission looks like this, one byte at a time:
//
//	0x01 | payload ... | 0x03 | CRC-8
//	SYNC                 END    checksum
//
// Every byte is split into two 4-bit halves and each half is one Discord
// message, so a payload of n bytes costs 2*(n+3) messages.

const (
	Sync0 byte = 0x01
	End   byte = 0x03

	MaxPayload = 100
)

// SYNC takes two messages (4 bits each)
var syncNibbles = [2]byte{
	Sync0 >> 4,
	Sync0 & 0x0F,
}

// Calculate CRC-8 checksum for the payload
func CRC8(data []byte) byte {
	var crc byte
	for _, b := range data {
		crc ^= b

		for i := 0; i < 8; i++ {
			if crc&0x80 != 0 {
				crc = (crc << 1) ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}

// Convert a nibble (4 bits) into a boolean array
func NibbleToBits(n byte) [BitsPerMsg]bool {
	var bits [BitsPerMsg]bool
	for i := range bits {
		bits[i] = (n>>(BitsPerMsg-1-i))&1 == 1
	}
	return bits
}

// Convert a boolean array back into a nibble
func BitsToNibble(bits [BitsPerMsg]bool) byte {
	var n byte
	for i, bit := range bits {
		if bit {
			n |= 1 << (BitsPerMsg - 1 - i)
		}
	}
	return n
}

// Check if the payload is valid
func ValidatePayload(payload []byte) error {
	if len(payload) == 0 {
		return fmt.Errorf("message is empty")
	}
	if len(payload) > MaxPayload {
		return fmt.Errorf("message is too long: %d bytes (max %d)",
			len(payload), MaxPayload)
	}
	// Anything below 0x20 could be mistaken for a marker
	for i, b := range payload {
		if b < 0x20 {
			return fmt.Errorf("invalid character at byte %d (0x%02X)", i, b)
		}
	}
	return nil
}

// Wraps payload as SYNC, payload, END, CRC-8. The checksum only
// covers the payload itself, not the markers
func BuildFrame(payload []byte) ([]byte, error) {
	if err := ValidatePayload(payload); err != nil {
		return nil, err
	}
	frame := make([]byte, 0, len(payload)+3)
	frame = append(frame, Sync0)
	frame = append(frame, payload...)
	frame = append(frame, End)
	frame = append(frame, CRC8(payload))
	return frame, nil
}

// Split every byte into two messages containing 4 bits each
func BytesToMessages(data []byte) [][BitsPerMsg]bool {
	var messages [][BitsPerMsg]bool
	for _, b := range data {
		high := NibbleToBits(b >> 4)
		low := NibbleToBits(b & 0x0F)
		messages = append(messages, high, low)
	}
	return messages
}

// Frame is one transmission Bob found. When OK is false ->
// Payload holds whatever was read before things went wrong
// and Problem says what went wrong
type Frame struct {
	Payload string
	OK      bool
	Problem string
}

// Takes the bits of every message Alice sent, oldest first, and
// pulls out every frame it can find. Broken frames come back too (with OK set
// to false), so Bob can say what went wrong instead of just staying quiet.
func ParseFrames(messages [][BitsPerMsg]bool) []Frame {
	var nibbles []byte
	// One message = one nibble
	for _, bits := range messages {
		nibbles = append(nibbles, BitsToNibble(bits))
	}
	var frames []Frame

	// Slide along one nibble at a time looking for SYNC
	for i := 0; i+len(syncNibbles) <= len(nibbles); {
		if !syncAt(nibbles, i) {
			i++
			continue
		}
		// Try to read the frame after SYNC
		frame, next, foundEnd := readFrame(
			nibbles, i+len(syncNibbles),
		)
		frames = append(frames, frame)
		// If we made it to END, skip the whole frame. If not, that SYNC
		// might have been a false start, so just move on by one nibble.
		if foundEnd {
			i = next
		} else {
			i++
		}
	}
	return frames
}

// Check if SYNC starts at the given position
func syncAt(nibbles []byte, pos int) bool {
	for i, n := range syncNibbles {
		if nibbles[pos+i] != n {
			return false
		}
	}
	return true
}

// Read a frame until END is found, then check the CRC
func readFrame(nibbles []byte, pos int) (Frame, int, bool) {
	var payload []byte
	for {
		// Read the next byte
		b, ok := byteAt(nibbles, pos)
		if !ok {
			return badFrame(payload, "missing END marker"), pos, false
		}
		pos += 2
		// Stop reading when END is found
		if b == End {
			break
		}
		// Control bytes should not appear in the payload
		if b < 0x20 {
			return badFrame(payload,
				fmt.Sprintf("unexpected control byte 0x%02X", b)), pos, false
		}
		// Stop if the payload is too long
		if len(payload) == MaxPayload {
			return badFrame(payload, "payload limit reached without END"), pos, false
		}
		payload = append(payload, b)
	}

	// Read the checksum after END
	receivedCRC, ok := byteAt(nibbles, pos)
	if !ok {
		return badFrame(payload, "missing checksum"), pos, true
	}
	pos += 2
	// Compare received checksum with calculated checksum
	expectedCRC := CRC8(payload)
	if receivedCRC != expectedCRC {
		return badFrame(payload,
			fmt.Sprintf("checksum mismatch: got 0x%02X, expected 0x%02X",
				receivedCRC, expectedCRC)), pos, true
	}
	return Frame{
		Payload: string(payload),
		OK:      true,
	}, pos, true
}

// Create a frame result when decoding fails
func badFrame(payload []byte, problem string) Frame {
	return Frame{
		Payload: string(payload),
		OK:      false,
		Problem: problem,
	}
}

// Joins the nibbles at pos and pos+1 back into a byte. The bool is
// false if the messages ran out first
func byteAt(nibbles []byte, pos int) (byte, bool) {
	if pos+1 >= len(nibbles) {
		return 0, false
	}
	b := (nibbles[pos] << 4) | nibbles[pos+1]
	return b, true
}
