package main

import (
	"log"
	"os"

	"lilfella/downloader/audio"
	"lilfella/downloader/visual"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func main() {
	if err := loadEnvFile(".env"); err != nil {
		log.Fatal(err)
	}

	logFile, err := initLogging()
	if err != nil {
		log.Fatal(err)
	}
	defer logFile.Close()

	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN is not set")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatal(err)
	}

	platforms := []audio.Platform{
		audio.NewSpotifyPlatform(os.Getenv("SPOTIFY_CLIENT_ID"), os.Getenv("SPOTIFY_CLIENT_SECRET")),
		audio.NewDeezerPlatform(),
		audio.NewYouTubePlatform(os.Getenv("YOUTUBE_API_KEY")),
		audio.NewAppleMusicPlatform(),
	}

	log.Printf("Bot started as @%s", bot.Self.UserName)

	updates := bot.GetUpdatesChan(tgbotapi.UpdateConfig{Offset: 0, Timeout: 60})
	for update := range updates {
		if update.Message == nil {
			continue
		}
		log.Printf("incoming message: update_id=%d chat_id=%d message_id=%d chat_type=%s", update.UpdateID, update.Message.Chat.ID, update.Message.MessageID, update.Message.Chat.Type)
		if update.Message.Sticker != nil {
			if !update.Message.Chat.IsPrivate() {
				continue
			}
			log.Printf("sticker processing started: chat_id=%d message_id=%d", update.Message.Chat.ID, update.Message.MessageID)
			handleSticker(bot, update.Message)
			continue
		}
		if mediaURL, mediaType, ok := visual.FindDownloadableMediaInMessage(update.Message); ok {
			log.Printf("downloadable media detected: type=%s chat_id=%d message_id=%d", mediaType, update.Message.Chat.ID, update.Message.MessageID)
			if update.Message.Chat.IsPrivate() {
				handleDownloadableMedia(bot, update.Message, mediaURL, mediaType)
			} else if isGroupChat(update.Message.Chat) {
				go handleDownloadableMedia(bot, update.Message, mediaURL, mediaType)
			}
			continue
		}

		switch {
		case isGroupChat(update.Message.Chat):
			if _, ok := findSourcePlatform(update.Message.Text, platforms); !ok {
				continue
			}
			go handleMessage(bot, update.Message, platforms, true)
		case update.Message.Chat.IsPrivate():
			handleMessage(bot, update.Message, platforms, false)
		}
	}
}

// isGroupChat reports whether chat is a group or a supergroup.
func isGroupChat(chat *tgbotapi.Chat) bool {
	return chat.IsGroup() || chat.IsSuperGroup()
}
