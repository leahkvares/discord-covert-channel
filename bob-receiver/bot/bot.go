package bot

import (
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/bwmarrin/discordgo"
)

func checkNilErr(e error) {
	if e != nil {
		log.Fatal("Error message")
	}
}

func Run() {

	token := os.Getenv("BOB_TOKEN")
	guildId := os.Getenv("GUILD_ID")

	// create a session
	discord, err := discordgo.New("Bot " + token)
	checkNilErr(err)

	commands := []*discordgo.ApplicationCommand{
		{
			Name: "decode-message",
			Description: "decode a message sent to Bob from Alice",
		}
	}

	// add a event handler
	discord.AddHandler(messageCreate)
	discord.AddHandler(handleCommands)

	// open session
	discord.Open()
	defer discord.Close() // close session, after function termination

	fmt.Println("Registering commands")

	for _, cmd := range commands {
		_, err := discord.ApplicationCommandCreate(discord.State.User.ID, guildId, cmd)

		checkNilErr(err)
	}

	// keep bot running untill there is NO os interruption (ctrl + C)
	fmt.Println("Bot running....")
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
}

func handleCommands(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type == discordgo.InteractionApplicationCommand {
		cmdData := i.ApplicationCommandData()

		if cmdData.Name == "decode-message" {
			// Decode message from Alice
		}
	}
}

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Ignore all messages created by the bot itself
	if m.Author.ID == s.State.User.ID {
		return
	}

	// If the message is "ping" reply with "Pong!"
	if m.Content == "hi" {
		s.ChannelMessageSend(m.ChannelID, "the goat???")
	}
}