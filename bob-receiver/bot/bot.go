package bot

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"common"

	"github.com/bwmarrin/discordgo"
)

const (
	historyLimit = 1000 // how many messages back to look
	maxShown     = 5    // only show this many of the latest transmissions
)

// decode-message slash command, it takes no options and
// always decodes the channel it's used in
var decodeCommand = &discordgo.ApplicationCommand{
	Name:        "decode-message",
	Description: "Decode secret messages sent by Alice",
}

// Start Bob and wait for commands
func Run() {
	token := requireEnv("BOB_TOKEN")
	aliceID := requireEnv("ALICE_USER_ID")
	guildID := os.Getenv("GUILD_ID")

	s, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatal("Failed to create Discord session:", err)
	}

	s.Identify.Intents = discordgo.IntentsGuilds

	// Handle the /decode-message command
	s.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		onInteraction(s, i, aliceID)
	})

	if err := s.Open(); err != nil {
		log.Fatal("Failed to connect to Discord:", err)
	}
	defer s.Close()

	// Register the slash command
	_, err = s.ApplicationCommandCreate(s.State.User.ID, guildID, decodeCommand)
	if err != nil {
		log.Fatal("Failed to register command:", err)
	}
	log.Println("Bob is running. Press Ctrl+C to stop.")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}

// Called when someone uses /decode-message
func onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate, aliceID string) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	if i.ApplicationCommandData().Name != "decode-message" {
		return
	}
	// Acknowledge the command since decoding might take some time
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
		},
	})
	if err != nil {
		log.Println("Failed to respond:", err)
		return
	}
	// Decode messages from the current channel
	result, err := decodeChannel(s, i.ChannelID, aliceID)
	if err != nil {
		result = "Failed to decode messages: " + err.Error()
		log.Println(err)
	}
	// Update the response with the result
	_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Content: &result,
	})
	if err != nil {
		log.Println("Failed to send result:", err)
	}
}

// checks the users who reacted with each emoji and compares their IDs with aliceID.
func reactedByAlice(s *discordgo.Session, msg *discordgo.Message, aliceID string) (bool, error) {
	for _, reaction := range msg.Reactions {
		if reaction == nil || reaction.Emoji == nil {
			continue
		}

		emoji := reaction.Emoji.Name
		// Custom emojis have to be passed as name:id
		if reaction.Emoji.ID != "" {
			emoji += ":" + reaction.Emoji.ID
		}
		after := ""
		// Discord hands out reactors 100 at a time
		for {
			users, err := s.MessageReactions(
				msg.ChannelID,
				msg.ID,
				emoji,
				100,
				"",
				after,
			)
			if err != nil {
				return false, err
			}
			for _, user := range users {
				if user.ID == aliceID {
					return true, nil
				}
			}
			// A page that isn't full means that was the last one
			if len(users) < 100 {
				break
			}
			after = users[len(users)-1].ID
		}
	}
	return false, nil
}

// fetch the history, keep Alice's 
// messages, read their bits, find frames, and turn it all into a report
func decodeChannel(s *discordgo.Session, channelID, aliceID string) (string, error) {
	history, err := fetchHistory(s, channelID, historyLimit)
	if err != nil {
		return "", err
	}
	var messages [][common.BitsPerMsg]bool
	// Only use messages sent by Alice
	for _, msg := range history {
		if isCovert(msg, aliceID) {
			bits := common.DecodeFeatures(msg)
			// Override reaction bit: only Alice's reactions count
			bits[3], err = reactedByAlice(s, msg, aliceID)
			if err != nil {
				return "", fmt.Errorf("checking reactions on message %s: %w", msg.ID, err)
			}
			messages = append(messages, bits)
		}
	}
	// Reconstruct the original frames
	frames := common.ParseFrames(messages)
	log.Printf("Checked %d messages, found %d from Alice and %d frames",
		len(history), len(messages), len(frames))
	return formatReport(len(history), len(messages), frames), nil
}

// Get recent messages from the channel
func fetchHistory(s *discordgo.Session, channelID string, limit int) ([]*discordgo.Message, error) {
	var history []*discordgo.Message
	before := ""

	// Discord only returns up to 100 messages per request
	for len(history) < limit {
		count := min(100, limit-len(history))
		page, err := s.ChannelMessages(channelID, count, before, "", "")
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		history = append(history, page...)
		if len(page) < count {
			break
		}
		before = page[len(page)-1].ID
	}
	// Discord returns newest first
	slices.Reverse(history)
	return history, nil
}

// Check if a message was sent by Alice
func isCovert(msg *discordgo.Message, aliceID string) bool {
	if msg.Author == nil || msg.Author.ID != aliceID {
		return false
	}
	// Only accept normal messages and replies
	return msg.Type == discordgo.MessageTypeDefault ||
		msg.Type == discordgo.MessageTypeReply
}

// Build the output shown after decoding
func formatReport(scanned, fromAlice int, frames []common.Frame) string {
	var result strings.Builder
	fmt.Fprintf(&result,
		"Checked %d messages. %d from Alice. Found %d transmissions.",
		scanned, fromAlice, len(frames))
	// Only display the latest transmissions
	if len(frames) > maxShown {
		frames = frames[len(frames)-maxShown:]
	}

	for _, frame := range frames {
		if frame.OK {
			fmt.Fprintf(&result, "\n✅ %s", quote(frame.Payload))
		} else {
			fmt.Fprintf(&result, "\n❌ %s (%s)",
				quote(frame.Payload), frame.Problem)
		}
	}
	// Discord messages cannot be longer than 2000 characters
	output := []rune(result.String())
	if len(output) > 2000 {
		return string(output[:1999]) + "…"
	}
	return string(output)
}

// Put decoded text inside quotes for Discord
func quote(text string) string {
	text = fmt.Sprintf("%q", text)
	text = strings.ReplaceAll(text, "`", "'")
	return "`" + text + "`"
}

// Read a required environment variable
func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("Missing environment variable: %s", name)
	}
	return value
}
