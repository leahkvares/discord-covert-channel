# Discord Covert Channel

A covert channel over Discord: one bot hides a text message in the way it sends
ordinary chat messages, and a second bot reads the channel history to recover it.

Alice posts a sequence of nondescript chat messages ("lol", "ok", "bruh", ...). The
contents of the sender's messages don't matter, but rather the extra attributes (features)
associated with the message are what is used by this covert channel. These features include:
- Whether the message is a reply,
- Did it go out as `@silent`,
- Were link embeds turned off, or
- Is there an emoji reaction attached to it.

The receiver (Bob) reads those four binary properties back from the channel history and
rebuilds the original text that the covert channel is intended to transmit.

## Codebase Structure
```
├── alice-sender
│   ├── bot
│   │   └── bot.go
│   ├── go.mod
│   ├── go.sum
│   └── main.go
├── bob-receiver
│   ├── bot
│   │   └── bot.go
│   ├── go.mod
│   ├── go.sum
│   └── main.go
├── common
│   ├── features.go
│   ├── go.mod
│   ├── go.sum
│   └── protocol.go
├── go.work
└── README.md
```

## How it works

Each message Alice sends carries 4 bits, so one byte of the secret takes two
messages (high half first, then low half). The bits come from these message
properties:

| Place value | Property  | What Alice does                           | What Bob checks                         |
|-------------|-----------|-------------------------------------------|-----------------------------------------|
| 8           | reply     | replies to her own previous message       | `MessageReference` is set               |
| 4           | silent    | sends it with the @silent flag            | `SUPPRESS_NOTIFICATIONS` flag is set    |
| 2           | no embeds | sends it with embeds suppressed           | `SUPPRESS_EMBEDS` flag is set           |
| 1           | reaction  | reacts to it with a random emoji          | Alice is one of the people who reacted  |

For example, `A` is `0x41`, or `0100 0001` in binary. That becomes two messages:
the first is sent as @silent and nothing else, the second is a plain message
that Alice reacts to.

Reactions are the only property other people can change, so Bob ignores
everyone else's reactions. A message only counts as "reacted" if Alice herself
reacted to it.

The mapping is defined once, as an ordered list in
[`common/features.go`](common/features.go). Both bots loop over that same list,
so if you swap or reorder a property, the sender and receiver stay in sync.

### Framing

Bob has to find the secret in a channel that might have other messages in it,
so Alice wraps it in a frame:

```
 0x01 | payload ... | 0x03 | CRC-8
 SYNC                 END    checksum
```

- `0x01` marks the start of a transmission.
- The payload is the secret itself, up to 100 bytes. Characters below `0x20`
  aren't allowed, so the markers can never show up inside the payload.
- `0x03` marks the end.
- The last byte is a CRC-8 (polynomial `0x07`, initial value `0`) over the
  payload only. If a reaction didn't land, or someone deleted one of Alice's
  messages, the checksum won't match and Bob reports a broken frame instead of
  printing garbage.

A secret of n characters costs `2 x (n + 3)` Discord messages, so "hello" is 16
messages. Alice waits 2 seconds between messages to stay under Discord's rate
limits, which puts "hello" at a bit over 30 seconds.

### Decoding after the fact

Bob doesn't listen in real time. When you run `/decode-message`, he fetches the
last 1000 messages in the channel through the REST API, keeps only Alice's,
reads the 4 bits off each one, and scans for frames. He's always looking at the
final state of each message, so it doesn't matter whether Bob was even online
while Alice was sending. He shows the 5 most recent transmissions, each marked
as good or with the reason it failed.

The framing, CRC and frame parser are in
[`common/protocol.go`](common/protocol.go).

## Project layout

```
common/          code shared by both bots
  features.go    which message property carries which bit
  protocol.go    framing, CRC-8, splitting bytes into 4-bit chunks, parsing
alice-sender/    sender bot, registers /send-message
bob-receiver/    receiver bot, registers /decode-message
go.work          Go workspace that ties the three modules together
```

## Setup

You'll need Go 1.27 or newer (`go.work` pins 1.27.2) and two applications in
the [Discord Developer Portal](https://discord.com/developers/applications), one
for Alice and one for Bob.

1. Create both applications and copy each bot's token.
2. Invite both bots to your server with the `bot` and `applications.commands`
   scopes. In the channel you plan to use, Alice needs Send Messages, Add
   Reactions and Read Message History. Bob needs View Channel and Read Message
   History. 
3. Copy `.env.example` to `.env` and fill it in:

   | Variable        | What it is |
   |-----------------|------------|
   | `ALICE_TOKEN`   | Alice's bot token |
   | `BOB_TOKEN`     | Bob's bot token |
   | `GUILD_ID`      | Your server's ID. Optional, but without it the slash commands are registered globally and can take a while to show up. |
   | `ALICE_USER_ID` | Alice's user ID. Bob only decodes messages from this account. |

   To copy IDs, turn on Developer Mode in Discord (Settings > Advanced), then
   right-click the server or the bot.

The bots read these from the environment and don't load `.env` themselves, so
export them in each terminal before starting a bot. On macOS or Linux:

```bash
set -a; source .env; set +a
```

On Windows PowerShell, set them one by one, e.g. `$env:ALICE_TOKEN = "..."`.

## Running it

Start each bot in its own terminal, from the repo root:

```bash
go run ./alice-sender
```

```bash
go run ./bob-receiver
```

Then, in Discord:

1. In a channel both bots can see, run `/send-message message:hello`. Alice
   replies with how many messages she's about to send, then starts posting.
   Wait until she says "Message sent successfully."
2. In the same channel, run `/decode-message`. Bob answers with a reply only
   you can see, listing what he found.

There's a `debug` flag at the top of
[`alice-sender/bot/bot.go`](alice-sender/bot/bot.go). It's on right now, which
makes Alice's replies public and includes the raw frame bytes in hex. Turn it
off for a cleaner demo.

## Limitations

- Sending messages takes time (about 4 seconds per character) in order to seem less 
suspicious, but this can cause long message transmission times.
- Alice handles one transmission at a time, meaning that attempting to use `/send-message`
a second time while Alice is still sending is not permitted.
- In order to prevent long processing times, secrets are capped at 100 bytes, and Bob only parses the most recent 1000 messages sent in the Discord channel.
- Alice never acknowledges that a message was sent, so a lost message does not get re-transmitted.
- The current set of message content choices can be suspicious in large quantities. This is a
limitation of a non-context-aware message for the proof of concept. 
