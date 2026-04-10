package main

import "github.com/bwmarrin/discordgo"

func xoCommands() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{
			Name:        "xo",
			Description: "Open the XO mini-game menu.",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Invite a specific player immediately.",
					Required:    false,
				},
			},
		},
	}
}
