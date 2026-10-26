package bot

import (
	"fmt"
	"log"
	"time"
	"os"
	"os/signal"
	"syscall"
	"strings"

	"common"

	"github.com/bwmarrin/discordgo"
)

var debug bool = true

type SendContext struct {
	ChannelID   string
	MentionUser string // user ID to mention when Mention is set
	MentionRole string // role ID to mention when MentionRole is set
	ReplyToID   string // message ID to reply to when Reply is set
}

func checkNilErr(e error) {
	if e != nil {
		log.Fatal("Error message")
	}
}

func Run() {

	token := os.Getenv("ALICE_TOKEN")
	GuildID := os.Getenv("GUILD_ID")

	// create a session
	discord, err := discordgo.New("Bot " + token)
	checkNilErr(err)

	// slash command registration
	commands := []*discordgo.ApplicationCommand{
		{
			Name: "send-message",
			Description: "send a message to Bob as Alice",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "message",
					Description: "the secret message to encode and send",
					Required:    true,
				},
			},
		},
	}

	// add a event handler
	discord.AddHandler(messageCreate)
	discord.AddHandler(sendMessage)

	// open session
	discord.Open()
	defer discord.Close() // close session, after function termination

	fmt.Println("Registering commands")
	// registeredCommands := make([]*discordgo.ApplicationCommand, len(commands))
	for _, cmd := range commands {
		_, err := discord.ApplicationCommandCreate(discord.State.User.ID, GuildID, cmd)
		checkNilErr(err)
	}

	// keep bot running untill there is NO os interruption (ctrl + C)
	fmt.Println("Bot running....")
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-c

}

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Ignore all messages created by the bot itself
	if m.Author.ID == s.State.User.ID {
		return
	}

	// If the message is "ping" reply with "Pong!"
	if m.Content == "speak to me" {
		s.ChannelMessageSend(m.ChannelID, "ok")
	}
}

func sendMessage(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type == discordgo.InteractionApplicationCommand {
		cmdData := i.ApplicationCommandData()

		if cmdData.Name == "send-message" {
			var flag discordgo.MessageFlags
			if !debug {
				flag = discordgo.MessageFlagsEphemeral
			}

			message := cmdData.Options[0].StringValue()
			var content string

			bits := common.StringToBits(message)
			
			binaryString := ""

			for i, b := range bits {
				for _, bit := range b {
					if bit {
						binaryString += "1"
					} else {
						binaryString += "0"
					}
				}

				if i < len(bits) - 1 {
					binaryString += " "
				}
			}

			content = fmt.Sprintf("you want to send `%s`. the bits are `%s`", message, binaryString)

			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Content: content,
					Flags: flag,
				},
			})

			checkNilErr(err)

			ctx := SendContext{
				ChannelID: i.ChannelID,
				MentionUser: "1556872930091077752",
				MentionRole: "1564075318115836085",
				ReplyToID: "1558277324539957401",
			}

			for _, b := range bits {
				props := common.EncodeFeatures(b, "yo")
				SendCovertMessage(s, ctx, props)
				time.Sleep(3 * time.Second)
			}
			
			// type SendContext struct {
			// 	ChannelID   string
			// 	MentionUser string // user ID to mention when Mention is set
			// 	MentionRole string // role ID to mention when MentionRole is set
			// 	ReplyToID   string // message ID to reply to when Reply is set
			// }
		}

	}
}

func SendCovertMessage(s *discordgo.Session, ctx SendContext, p common.CovertMsgProperties) error {
	// ---- features that go on the initial message ----
	content := p.Text
	allowed := &discordgo.MessageAllowedMentions{}

	if p.Mention {
		content += fmt.Sprintf(" <@%s>", ctx.MentionUser)
		allowed.Users = append(allowed.Users, ctx.MentionUser)
	}
	if p.MentionRole {
		content += fmt.Sprintf(" <@&%s>", ctx.MentionRole)
		allowed.Roles = append(allowed.Roles, ctx.MentionRole)
	}

	send := &discordgo.MessageSend{Content: content, AllowedMentions: allowed}

	if p.Attachment {
		send.Files = []*discordgo.File{{
			Name:        "note.txt",
			ContentType: "text/plain",
			Reader:      strings.NewReader("ok"), // tiny innocuous file
		}}
	}
	if p.Reply {
		send.Reference = &discordgo.MessageReference{
			MessageID: ctx.ReplyToID,
			ChannelID: ctx.ChannelID,
		}
	}

	msg, err := s.ChannelMessageSendComplex(ctx.ChannelID, send)
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}

	// ---- features that require the message to already exist ----
	if p.Edit {
		// Must preserve content (mentions live in it!) and actually change something.
		if _, err := s.ChannelMessageEdit(ctx.ChannelID, msg.ID, content+"."); err != nil {
			return fmt.Errorf("edit: %w", err)
		}
	}
	if p.React {
		if err := s.MessageReactionAdd(ctx.ChannelID, msg.ID, "👍"); err != nil {
			return fmt.Errorf("react: %w", err)
		}
	}
	if p.Thread {
		if _, err := s.MessageThreadStartComplex(ctx.ChannelID, msg.ID, &discordgo.ThreadStart{
			Name:                "re",
			AutoArchiveDuration: 60,
		}); err != nil {
			return fmt.Errorf("thread: %w", err)
		}
	}

	return nil
}