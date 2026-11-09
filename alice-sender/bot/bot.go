package bot

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"common"

	"github.com/bwmarrin/discordgo"
)

var debug = true

// Delay between messages to avoid rate limiting
const sendDelay = time.Second

// Random text for Discord messages
var fillers = []string{
	"lol", "ok", "yeah", "fr", "true", "same", "lmao", "nice",
	"wait what", "haha", "real", "bruh", "idk", "maybe", "sure",
}

// Discord command for sending secret messages
var sendCommand = &discordgo.ApplicationCommand{
	Name:        "send-message",
	Description: "Send a secret message to Bob",
	Options: []*discordgo.ApplicationCommandOption{{
		Type:        discordgo.ApplicationCommandOptionString,
		Name:        "message",
		Description: "The secret message to send",
		Required:    true,
		MaxLength:   common.MaxPayload,
	}},
}

// Prevent multiple transmissions at the same time
var sending sync.Mutex

// Image used when the attachment bit is enabled
var attachmentPNG = makeAttachmentImage()

// Start Alice and wait for commands
func Run() {
	token := requireEnv("ALICE_TOKEN")
	guildID := os.Getenv("GUILD_ID")

	s, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatal("Failed to create Discord session:", err)
	}

	s.Identify.Intents = discordgo.IntentsGuilds
	s.AddHandler(onInteraction)

	if err := s.Open(); err != nil {
		log.Fatal("Failed to connect to Discord:", err)
	}
	defer s.Close()

	// Register the slash command
	_, err = s.ApplicationCommandCreate(s.State.User.ID, guildID, sendCommand)
	if err != nil {
		log.Fatal("Failed to register command:", err)
	}

	log.Println("Alice is running. Press Ctrl+C to stop.")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}

// Called when someone uses /send-message
func onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()
	if data.Name != "send-message" || len(data.Options) == 0 {
		return
	}

	text := data.Options[0].StringValue()

	// Convert the text into a frame
	frame, err := common.BuildFrame([]byte(text))
	if err != nil {
		respond(s, i, "Cannot send message: "+err.Error())
		return
	}

	// Check if Alice is already sending something
	if !sending.TryLock() {
		respond(s, i, "Already sending a message.")
		return
	}
	defer sending.Unlock()

	// Convert each byte into two messages
	messages := common.BytesToMessages(frame)

	status := fmt.Sprintf(
		"Sending %d bytes using %d Discord messages.",
		len(text), len(messages),
	)

	if debug {
		status += fmt.Sprintf("\nFrame: `% X`", frame)
	}

	respond(s, i, status)

	// Send all encoded messages
	err = transmit(s, i.ChannelID, messages)
	if err != nil {
		log.Println("Transmission failed:", err)
		followUp(s, i, "Failed to send message: "+err.Error())
		return
	}

	log.Printf("Sent %d bytes using %d messages",
		len(frame), len(messages))

	followUp(s, i, "Message sent successfully.")
}

// Send each group of 4 bits as a Discord message
func transmit(s *discordgo.Session, channelID string, messages [][common.BitsPerMsg]bool) error {
	prevID := ""

	for index, bits := range messages {
		// Delay after the first message
		if index > 0 {
			time.Sleep(sendDelay)
		}

		// Pick random filler text
		text := fillers[rand.IntN(len(fillers))]

		// Convert bits into Discord message properties
		properties := common.EncodeFeatures(bits, text)

		// Send the message
		sent, err := sendCovert(s, channelID, prevID, properties)
		if err != nil {
			return fmt.Errorf(
				"failed to send message %d: %w",
				index+1, err,
			)
		}

		// Save message ID in case the next message is a reply
		prevID = sent.ID
	}

	return nil
}

// Create a Discord message with the required features
func sendCovert(s *discordgo.Session, channelID, prevID string, p common.CovertMsgProperties) (*discordgo.Message, error) {
	message := &discordgo.MessageSend{
		Content: p.Text,
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{},
		},
	}

	// Reply to the previous message
	if p.Reply {
		if prevID == "" {
			return nil, fmt.Errorf("cannot reply without a previous message")
		}

		message.Reference = &discordgo.MessageReference{
			MessageID: prevID,
			ChannelID: channelID,
		}
	}

	// Send without notifications
	if p.Silent {
		message.Flags |= discordgo.MessageFlagsSuppressNotifications
	}

	// Disable link embeds
	if p.NoEmbeds {
		message.Flags |= discordgo.MessageFlagsSuppressEmbeds
	}

	// Add an image attachment
	if p.Attachment {
		message.Files = []*discordgo.File{{
			Name:        "image.png",
			ContentType: "image/png",
			Reader:      bytes.NewReader(attachmentPNG),
		}}
	}

	return s.ChannelMessageSendComplex(channelID, message)
}

// Respond to the /send-message command
func respond(s *discordgo.Session, i *discordgo.InteractionCreate, text string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: text,
			Flags:   replyFlags(),
		},
	})

	if err != nil {
		log.Println("Failed to respond:", err)
	}
}

// Send a follow-up after the transmission finishes
func followUp(s *discordgo.Session, i *discordgo.InteractionCreate, text string) {
	_, err := s.FollowupMessageCreate(i.Interaction, false, &discordgo.WebhookParams{
		Content: text,
		Flags:   replyFlags(),
	})

	if err != nil {
		log.Println("Failed to send follow-up:", err)
	}
}

// Decide if the response should be public or private
func replyFlags() discordgo.MessageFlags {
	if debug {
		return 0
	}

	return discordgo.MessageFlagsEphemeral
}

// Generate a small PNG image for the attachment feature
func makeAttachmentImage() []byte {
	const size = 64

	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Create a simple gradient
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(x * 4),
				G: uint8(y * 4),
				B: 160,
				A: 255,
			})
		}
	}

	var buffer bytes.Buffer

	err := png.Encode(&buffer, img)
	if err != nil {
		log.Fatal("Failed to create attachment:", err)
	}

	return buffer.Bytes()
}

// Read a required environment variable
func requireEnv(name string) string {
	value := os.Getenv(name)

	if value == "" {
		log.Fatalf("Missing environment variable: %s", name)
	}

	return value
}
