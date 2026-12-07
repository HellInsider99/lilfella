package main

import (
	"fmt"
	"log"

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
