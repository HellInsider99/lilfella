package main

import (
	"errors"
	"fmt"
	"log"

	"lilfella/downloader/visual"
	"lilfella/helpers"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// handleDownloadableMedia posts a status message, then downloads the linked
// media and shows it in place of that message.
func handleDownloadableMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, rawURL, mediaType string) {
	log.Printf("media download started: type=%s chat_id=%d message_id=%d", mediaType, message.Chat.ID, message.MessageID)
	status := tgbotapi.NewMessage(message.Chat.ID, "⏳ Посилання отримано. Починаю завантаження медіа...")
	status.DisableNotification = true
	if isGroupChat(message.Chat) {
		status.ReplyToMessageID = message.MessageID
	}
	statusMessage, err := bot.Send(status)
	if err != nil {
		log.Printf("failed to send media status: type=%s chat_id=%d message_id=%d: %v", mediaType, message.Chat.ID, message.MessageID, err)
		return
	}

	switch mediaType {
	case visual.LinkTwitter:
		handleTwitterMedia(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkInstagram:
		handleInstagramMedia(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkReddit:
		handleRedditMedia(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkYouTubeShorts:
		handleYouTubeVideo(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkTikTok:
		handleTikTokMedia(bot, message, statusMessage.MessageID, rawURL)
	default:
		log.Printf("unsupported media type: type=%q chat_id=%d message_id=%d", mediaType, message.Chat.ID, message.MessageID)
		failMediaStatus(bot, message, statusMessage.MessageID)
	}
}

// failMediaStatus replaces the status message with the download error text.
func failMediaStatus(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int) {
	editStatus(bot, message.Chat.ID, statusID, "❌ Не вдалося завантажити або надіслати медіа 😕")
}

// failMediaSendStatus replaces the status message with the error text for a
// failed send: a specific one if a GIF was too large, the general one otherwise.
func failMediaSendStatus(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, err error) {
	if errors.Is(err, errGIFTooLarge) {
		editStatus(bot, message.Chat.ID, statusID, "❌ GIF завеликий: Telegram приймає GIF до 20 МБ 😕")
		return
	}
	failMediaStatus(bot, message, statusID)
}

// handleTwitterMedia sends the photos and videos of an X/Twitter post.
func handleTwitterMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	media, text, err := visual.TwitterMedia(rawURL)
	if err != nil {
		log.Printf("Twitter media resolution failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	if len(media) == 1 {
		item := media[0]
		captionHTML := helpers.MediaCaption(text)
		var err error
		switch item.Type {
		case helpers.MediaImage:
			err = deliverPhotoURL(bot, message, statusID, item.URL, captionHTML)
		case helpers.MediaVideo:
			err = deliverVideoURL(bot, message, statusID, item.URL, captionHTML)
		case helpers.MediaGIF:
			err = deliverAnimationURL(bot, message, statusID, item.URL, captionHTML)
		default:
			err = fmt.Errorf("unsupported Twitter media type %q", item.Type)
		}
		if err != nil {
			log.Printf("Twitter media send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaSendStatus(bot, message, statusID, err)
			return
		}
		log.Printf("Twitter media sent: count=1 has_caption=%t chat_id=%d message_id=%d", text != "", message.Chat.ID, message.MessageID)
		return
	}
	caption := helpers.NewCaptionOnce(helpers.MediaCaption(text))
	// Consecutive photos are collected and sent as albums, keeping post order.
	var pendingPhotos []string
	flushPhotos := func() bool {
		if len(pendingPhotos) == 0 {
			return true
		}
		err := sendPhotoURLs(bot, message, pendingPhotos, caption.Take())
		pendingPhotos = nil
		if err != nil {
			log.Printf("Twitter photo send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaStatus(bot, message, statusID)
			return false
		}
		return true
	}
	for _, item := range media {
		switch item.Type {
		case helpers.MediaImage:
			pendingPhotos = append(pendingPhotos, item.URL)
		case helpers.MediaVideo, helpers.MediaGIF:
			if !flushPhotos() {
				return
			}
			send := sendVideoURL
			if item.Type == helpers.MediaGIF {
				send = sendAnimationURL
			}
			if err := send(bot, message, item.URL, caption.Take()); err != nil {
				log.Printf("Twitter video send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
				failMediaSendStatus(bot, message, statusID, err)
				return
			}
		default:
			log.Printf("unsupported Twitter media type: type=%q url=%q chat_id=%d message_id=%d", item.Type, item.URL, message.Chat.ID, message.MessageID)
			failMediaStatus(bot, message, statusID)
			return
		}
	}
	if !flushPhotos() {
		return
	}
	log.Printf("Twitter media sent: count=%d has_caption=%t chat_id=%d message_id=%d", len(media), text != "", message.Chat.ID, message.MessageID)
	deleteMessage(bot, message.Chat.ID, statusID)
}

// handleInstagramMedia sends the media of an Instagram post, reel or carousel.
func handleInstagramMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	post, cleanup, err := visual.InstagramMedia(rawURL)
	if err != nil {
		log.Printf("Instagram download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	defer cleanup()
	if err := deliverMediaFiles(bot, message, statusID, post.Items, helpers.MediaCaption(post.Description)); err != nil {
		log.Printf("Instagram media send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	log.Printf("Instagram media sent: count=%d has_caption=%t chat_id=%d message_id=%d", len(post.Items), post.Description != "", message.Chat.ID, message.MessageID)
}

// handleRedditMedia sends the images and videos of a Reddit post.
func handleRedditMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	media, text, err := visual.RedditMedia(rawURL)
	if err != nil {
		log.Printf("Reddit media resolution failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	if len(media) == 1 {
		captionHTML := helpers.MediaCaption(text)
		switch media[0].Type {
		case helpers.MediaImage:
			err = deliverPhotoURL(bot, message, statusID, media[0].URL, captionHTML)
		case helpers.MediaGIF:
			err = deliverAnimationURL(bot, message, statusID, media[0].URL, captionHTML)
		default:
			filePath, cleanup, downloadErr := visual.RedditVideo(rawURL)
			if downloadErr != nil {
				log.Printf("Reddit video download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, downloadErr)
				failMediaStatus(bot, message, statusID)
				return
			}
			err = deliverLocalVideo(bot, message, statusID, filePath, captionHTML)
			cleanup()
		}
		if err != nil {
			log.Printf("Reddit media send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaSendStatus(bot, message, statusID, err)
			return
		}
		log.Printf("Reddit media sent: count=1 has_caption=%t chat_id=%d message_id=%d", text != "", message.Chat.ID, message.MessageID)
		return
	}
	caption := helpers.NewCaptionOnce(helpers.MediaCaption(text))
	// Consecutive photos are collected and sent as albums, keeping post order.
	var pendingPhotos []string
	flushPhotos := func() bool {
		if len(pendingPhotos) == 0 {
			return true
		}
		err := sendPhotoURLs(bot, message, pendingPhotos, caption.Take())
		pendingPhotos = nil
		if err != nil {
			log.Printf("Reddit photo send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaStatus(bot, message, statusID)
			return false
		}
		return true
	}
	for _, item := range media {
		if item.Type == helpers.MediaImage {
			pendingPhotos = append(pendingPhotos, item.URL)
			continue
		}
		if !flushPhotos() {
			return
		}
		if item.Type == helpers.MediaGIF {
			if err := sendAnimationURL(bot, message, item.URL, caption.Take()); err != nil {
				log.Printf("Reddit GIF send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
				failMediaSendStatus(bot, message, statusID, err)
				return
			}
			continue
		}

		filePath, cleanup, err := visual.RedditVideo(rawURL)
		if err != nil {
			log.Printf("Reddit video download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaStatus(bot, message, statusID)
			return
		}
		err = sendLocalVideo(bot, message, filePath, caption.Take())
		cleanup()
		if err != nil {
			log.Printf("Reddit video send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
			failMediaStatus(bot, message, statusID)
			return
		}
	}
	if !flushPhotos() {
		return
	}
	log.Printf("Reddit media sent: count=%d has_caption=%t chat_id=%d message_id=%d", len(media), text != "", message.Chat.ID, message.MessageID)
	deleteMessage(bot, message.Chat.ID, statusID)
}

// handleYouTubeVideo sends a YouTube Shorts video.
func handleYouTubeVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	filePath, title, cleanup, err := visual.YouTubeVideo(rawURL)
	if err != nil {
		log.Printf("YouTube video download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	defer cleanup()
	if err := deliverLocalVideo(bot, message, statusID, filePath, helpers.MediaCaption(title)); err != nil {
		log.Printf("YouTube video send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	log.Printf("YouTube video sent: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
}

// handleTikTokMedia sends a TikTok video, or the pictures of a TikTok photo post.
func handleTikTokMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	if !visual.IsTikTokPhotoURL(rawURL) {
		filePath, description, cleanup, err := visual.TikTokVideo(rawURL)
		if err == nil {
			defer cleanup()
			if err := deliverLocalVideo(bot, message, statusID, filePath, helpers.MediaCaption(description)); err != nil {
				log.Printf("TikTok video send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
				failMediaStatus(bot, message, statusID)
				return
			}
			log.Printf("TikTok video sent: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
			return
		}
		// Short links can lead to photo posts, which yt-dlp can't download.
		log.Printf("TikTok video download failed; trying photo post: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
	}

	photos, description, cleanup, err := visual.TikTokPhotos(rawURL)
	if err != nil {
		log.Printf("TikTok download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	defer cleanup()
	if err := deliverMediaFiles(bot, message, statusID, photos, helpers.MediaCaption(description)); err != nil {
		log.Printf("TikTok photo send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	log.Printf("TikTok photos sent: count=%d chat_id=%d message_id=%d", len(photos), message.Chat.ID, message.MessageID)
}
