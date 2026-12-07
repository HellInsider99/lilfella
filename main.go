package main

import (
	"log"
	"os"
	"runtime/debug"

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
		message := update.Message
		if message == nil {
			continue
		}
		log.Printf("incoming message: update_id=%d chat_id=%d message_id=%d chat_type=%s", update.UpdateID, message.Chat.ID, message.MessageID, message.Chat.Type)
		if message.Sticker != nil {
			if !message.Chat.IsPrivate() {
				continue
			}
			log.Printf("sticker processing started: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
			runJob(func() { handleSticker(bot, message) })
			continue
		}
		if mediaURL, mediaType, ok := visual.FindDownloadableMediaInMessage(message); ok {
			log.Printf("downloadable media detected: type=%s chat_id=%d message_id=%d", mediaType, message.Chat.ID, message.MessageID)
			if message.Chat.IsPrivate() || isGroupChat(message.Chat) {
				runJob(func() { handleDownloadableMedia(bot, message, mediaURL, mediaType) })
			}
			continue
		}

		switch {
		case isGroupChat(message.Chat):
			if _, ok := findSourcePlatform(message.Text, platforms); !ok {
				continue
			}
			runJob(func() { handleMessage(bot, message, platforms, true) })
		case message.Chat.IsPrivate():
			runJob(func() { handleMessage(bot, message, platforms, false) })
		}
	}
}

// maxConcurrentJobs is how many messages the bot handles at the same time.
// Each can run yt-dlp and ffmpeg, so the limit keeps a burst of links from
// overloading the server. Messages over the limit wait for a free slot.
const maxConcurrentJobs = 3

// jobSlots holds one value per running job; a job waits while it is full.
var jobSlots = make(chan struct{}, maxConcurrentJobs)

// runJob handles a message in the background, so the update loop can go on
// reading messages while it runs. The job starts once fewer than
// maxConcurrentJobs jobs are running. A panic in the job is logged instead of
// stopping the bot.
func runJob(job func()) {
	go func() {
		jobSlots <- struct{}{}
		defer func() { <-jobSlots }()
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("message handler panicked: %v\n%s", recovered, debug.Stack())
			}
		}()
		job()
	}()
}

// isGroupChat reports whether chat is a group or a supergroup.
func isGroupChat(chat *tgbotapi.Chat) bool {
	return chat.IsGroup() || chat.IsSuperGroup()
}
