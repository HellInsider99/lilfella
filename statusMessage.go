package main

import (
	"fmt"
	"log"
	"strconv"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func editStatus(bot *tgbotapi.BotAPI, chatID int64, messageID int, text string) {
	if messageID == 0 {
		return
	}
	if _, err := bot.Send(tgbotapi.NewEditMessageText(chatID, messageID, text)); err != nil {
		log.Printf("failed to edit status message: %v", err)
	}
}

func editStatusHTML(bot *tgbotapi.BotAPI, chatID int64, messageID int, text string) {
	if messageID == 0 {
		return
	}

	message := tgbotapi.NewEditMessageText(chatID, messageID, text)
	message.ParseMode = tgbotapi.ModeHTML
	message.DisableWebPagePreview = true
	if _, err := bot.Send(message); err != nil {
		log.Printf("failed to edit HTML status message: %v", err)
		return
	}
	log.Printf("HTML status message edited: chat_id=%d status_message_id=%d", chatID, messageID)
}

// editStatusMedia turns the status message into a single photo, video or
// audio message. media is a tgbotapi.InputMedia* value carrying the caption.
func editStatusMedia(bot *tgbotapi.BotAPI, chatID int64, statusID int, media interface{}) error {
	if statusID == 0 {
		return fmt.Errorf("no status message to edit")
	}
	edit := tgbotapi.EditMessageMediaConfig{
		BaseEdit: tgbotapi.BaseEdit{ChatID: chatID, MessageID: statusID},
		Media:    media,
	}
	_, err := bot.Send(edit)
	return err
}

// editStatusAudio turns the status message into an audio message, with
// thumbnailPath (if not empty) as its cover.
//
// It builds the editMessageMedia request itself: go-telegram-bot-api v5.5.1
// uploads an InputMediaAudio's thumbnail under the audio's own field name, so
// Telegram never receives the cover. Android then finds artwork by itself, but
// iOS, macOS and Windows show none.
func editStatusAudio(bot *tgbotapi.BotAPI, chatID int64, statusID int, audioPath, thumbnailPath, captionHTML, title, performer string) error {
	if statusID == 0 {
		return fmt.Errorf("no status message to edit")
	}
	media := map[string]string{"type": "audio", "media": "attach://audio"}
	files := []tgbotapi.RequestFile{{Name: "audio", Data: tgbotapi.FilePath(audioPath)}}
	if thumbnailPath != "" {
		media["thumbnail"] = "attach://thumbnail"
		files = append(files, tgbotapi.RequestFile{Name: "thumbnail", Data: tgbotapi.FilePath(thumbnailPath)})
	}
	if captionHTML != "" {
		media["caption"] = captionHTML
		media["parse_mode"] = tgbotapi.ModeHTML
	}
	if title != "" {
		media["title"] = title
	}
	if performer != "" {
		media["performer"] = performer
	}

	params := tgbotapi.Params{
		"chat_id":    strconv.FormatInt(chatID, 10),
		"message_id": strconv.Itoa(statusID),
	}
	if err := params.AddInterface("media", media); err != nil {
		return fmt.Errorf("encode audio media: %w", err)
	}
	_, err := bot.UploadFiles("editMessageMedia", params, files)
	return err
}

func deleteMessage(bot *tgbotapi.BotAPI, chatID int64, messageID int) {
	if messageID == 0 {
		return
	}
	// deleteMessage returns `true`, not a Message, so it must go through
	// Request: Send would fail to decode the response even on success.
	if _, err := bot.Request(tgbotapi.NewDeleteMessage(chatID, messageID)); err != nil {
		log.Printf("failed to delete message: %v", err)
		return
	}
	log.Printf("status message deleted: chat_id=%d status_message_id=%d", chatID, messageID)
}
