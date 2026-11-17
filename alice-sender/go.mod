module alice-sender

go 1.27.2

// This bot imports the shared "common" module, which isn't published
// anywhere. It resolves through ../go.work, so run go commands from the
// repo root.

require (
	github.com/bwmarrin/discordgo v0.29.0 // indirect
	github.com/gorilla/websocket v1.4.2 // indirect
	golang.org/x/crypto v0.0.0-20210421170649-83a5a9bb288b // indirect
	golang.org/x/sys v0.0.0-20201119102817-f84b799fce68 // indirect
)
