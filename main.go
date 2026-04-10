package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("No .env file loaded, falling back to system environment")
	}

	token := os.Getenv("DISCORD_TOKEN")
	appID := os.Getenv("APP_ID")
	guildID := os.Getenv("GUILD_ID")

	if err := validateEnv(token, appID); err != nil {
		log.Fatal(err)
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("create Discord session: %v", err)
	}
	session.Identify.Intents = discordgo.IntentsGuilds

	app := NewApp(session, appID)
	session.AddHandler(app.onReady)
	session.AddHandler(app.onInteractionCreate)

	if err := session.Open(); err != nil {
		log.Fatalf("open Discord session: %v", err)
	}
	defer session.Close()

	registered, err := registerCommands(session, appID, guildID)
	if err != nil {
		log.Fatalf("register commands: %v", err)
	}
	defer unregisterCommands(session, appID, guildID, registered)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go app.runCleanupLoop(ctx)

	log.Printf("XO bot is running. Guild command mode: %t", guildID != "")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	cancel()
	log.Println("Shutting down XO bot")
}
