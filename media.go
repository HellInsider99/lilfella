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
	case visual.LinkBluesky:
		handleBlueskyMedia(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkInstagram:
		handleInstagramMedia(bot, message, statusMessage.MessageID, rawURL)
	case visual.LinkThreads:
		handleScrapedMedia(bot, message, statusMessage.MessageID, "Threads", rawURL, visual.ThreadsMedia)
	case visual.LinkFacebook:
		handleScrapedMedia(bot, message, statusMessage.MessageID, "Facebook", rawURL, visual.FacebookMedia)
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

// urlMediaItem is one photo, video or GIF of a post, given as a link.
type urlMediaItem struct {
	URL  string
	Type string
}

// urlMediaPost is a post whose media are links that Telegram can fetch.
type urlMediaPost struct {
	platform string
	items    []urlMediaItem
	// title is shown in bold over the text, for sites whose posts have one.
	title string
	text  string
	// downloadVideo saves a video item as a local file for upload. If it is
	// nil, Telegram fetches videos by their URL like photos.
	downloadVideo func(item urlMediaItem) (string, func(), error)
}

// sendURLMediaPost sends a post's media in post order, consecutive photos as
// albums. The post text is the caption of the first message, shown above the
// media as these sites show it. A post with text but no media is shown as the
// text alone.
func sendURLMediaPost(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, post urlMediaPost) {
	captionHTML := helpers.TitledMediaCaption(post.title, post.text)
	hasCaption := captionHTML != ""
	if len(post.items) == 0 {
		if !hasCaption {
			log.Printf("%s post has no media or text: chat_id=%d message_id=%d", post.platform, message.Chat.ID, message.MessageID)
			failMediaStatus(bot, message, statusID)
			return
		}
		editStatusHTML(bot, message.Chat.ID, statusID, helpers.TitledTextPost(post.title, post.text))
		log.Printf("%s text sent: chat_id=%d message_id=%d", post.platform, message.Chat.ID, message.MessageID)
		return
	}

	if len(post.items) == 1 {
		item := post.items[0]
		caption := captionAbove(captionHTML)
		var err error
		switch item.Type {
		case helpers.MediaImage:
			err = deliverPhotoURL(bot, message, statusID, item.URL, caption)
		case helpers.MediaGIF:
			err = deliverAnimationURL(bot, message, statusID, item.URL, caption)
		case helpers.MediaVideo:
			if post.downloadVideo == nil {
				err = deliverVideoURL(bot, message, statusID, item.URL, caption)
				break
			}
			filePath, cleanup, downloadErr := post.downloadVideo(item)
			if downloadErr != nil {
				log.Printf("%s video download failed: chat_id=%d message_id=%d: %v", post.platform, message.Chat.ID, message.MessageID, downloadErr)
				failMediaStatus(bot, message, statusID)
				return
			}
			err = deliverLocalVideo(bot, message, statusID, filePath, caption)
			cleanup()
		default:
			err = fmt.Errorf("unsupported %s media type %q", post.platform, item.Type)
		}
		if err != nil {
			log.Printf("%s media send failed: chat_id=%d message_id=%d: %v", post.platform, message.Chat.ID, message.MessageID, err)
			failMediaSendStatus(bot, message, statusID, err)
			return
		}
		log.Printf("%s media sent: count=1 has_caption=%t chat_id=%d message_id=%d", post.platform, hasCaption, message.Chat.ID, message.MessageID)
		return
	}

	firstCaption := helpers.NewCaptionOnce(captionHTML)
	nextCaption := func() mediaCaption { return captionAbove(firstCaption.Take()) }
	// Consecutive photos are collected and sent as albums, keeping post order.
	var pendingPhotos []string
	flushPhotos := func() bool {
		if len(pendingPhotos) == 0 {
			return true
		}
		err := sendPhotoURLs(bot, message, pendingPhotos, nextCaption())
		pendingPhotos = nil
		if err != nil {
			log.Printf("%s photo send failed: chat_id=%d message_id=%d: %v", post.platform, message.Chat.ID, message.MessageID, err)
			failMediaStatus(bot, message, statusID)
			return false
		}
		return true
	}
	for _, item := range post.items {
		if item.Type == helpers.MediaImage {
			pendingPhotos = append(pendingPhotos, item.URL)
			continue
		}
		if !flushPhotos() {
			return
		}
		var err error
		switch item.Type {
		case helpers.MediaGIF:
			err = sendAnimationURL(bot, message, item.URL, nextCaption())
		case helpers.MediaVideo:
			if post.downloadVideo == nil {
				err = sendVideoURL(bot, message, item.URL, nextCaption())
				break
			}
			filePath, cleanup, downloadErr := post.downloadVideo(item)
			if downloadErr != nil {
				log.Printf("%s video download failed: chat_id=%d message_id=%d: %v", post.platform, message.Chat.ID, message.MessageID, downloadErr)
				failMediaStatus(bot, message, statusID)
				return
			}
			err = sendLocalVideo(bot, message, filePath, nextCaption())
			cleanup()
		default:
			err = fmt.Errorf("unsupported %s media type %q (url %q)", post.platform, item.Type, item.URL)
		}
		if err != nil {
			log.Printf("%s media send failed: chat_id=%d message_id=%d: %v", post.platform, message.Chat.ID, message.MessageID, err)
			failMediaSendStatus(bot, message, statusID, err)
			return
		}
	}
	if !flushPhotos() {
		return
	}
	log.Printf("%s media sent: count=%d has_caption=%t chat_id=%d message_id=%d", post.platform, len(post.items), hasCaption, message.Chat.ID, message.MessageID)
	deleteMessage(bot, message.Chat.ID, statusID)
}

// handleTwitterMedia sends the photos and videos of an X/Twitter post, or its
// text if it has none.
func handleTwitterMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	media, text, err := visual.TwitterMedia(rawURL)
	if err != nil {
		log.Printf("Twitter media resolution failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	items := make([]urlMediaItem, len(media))
	for i, item := range media {
		items[i] = urlMediaItem(item)
	}
	sendURLMediaPost(bot, message, statusID, urlMediaPost{platform: "Twitter", items: items, text: text})
}

// handleBlueskyMedia sends the photos, videos and GIFs of a Bluesky post, or
// its text if it has no media.
func handleBlueskyMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	media, text, err := visual.BlueskyMedia(rawURL)
	if err != nil {
		log.Printf("Bluesky post resolution failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	items := make([]urlMediaItem, len(media))
	for i, item := range media {
		items[i] = urlMediaItem(item)
	}
	sendURLMediaPost(bot, message, statusID, urlMediaPost{
		platform: "Bluesky",
		items:    items,
		text:     text,
		// Bluesky videos are HLS playlists, which Telegram cannot fetch.
		downloadVideo: func(item urlMediaItem) (string, func(), error) {
			return visual.DownloadBlueskyVideo(item.URL)
		},
	})
}

// handleInstagramMedia sends the media of an Instagram post, reel or carousel,
// and then the carousel's music, if it has any.
func handleInstagramMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	post, cleanup, err := visual.InstagramMedia(rawURL)
	if err != nil {
		log.Printf("Instagram download failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	defer cleanup()
	if err := deliverMediaFiles(bot, message, statusID, post.Items, captionBelow(helpers.MediaCaption(post.Description))); err != nil {
		log.Printf("Instagram media send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	if post.Music != nil {
		// The pictures are already delivered, so a failure here is only logged.
		if err := sendInstagramMusic(bot, message, post.Music); err != nil {
			log.Printf("Instagram carousel music send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		}
	}
	log.Printf("Instagram media sent: count=%d has_caption=%t chat_id=%d message_id=%d", len(post.Items), post.Description != "", message.Chat.ID, message.MessageID)
}

// sendInstagramMusic sends the music of a carousel as an audio message.
func sendInstagramMusic(bot *tgbotapi.BotAPI, message *tgbotapi.Message, music *visual.InstagramAudio) error {
	audioMessage := tgbotapi.NewAudio(message.Chat.ID, tgbotapi.FilePath(music.Path))
	audioMessage.ReplyToMessageID = message.MessageID
	audioMessage.DisableNotification = true
	audioMessage.Performer = music.Artist
	audioMessage.Title = music.Title
	if audioMessage.Title == "" {
		audioMessage.Title = "Original audio"
	}
	_, err := bot.Send(audioMessage)
	return err
}

// handleScrapedMedia sends the photos and videos of a post read by the scraper
// service (Threads, Facebook), with its text above them as those sites show
// it, or the text alone if it has no media.
func handleScrapedMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, platform, rawURL string, fetch func(string) (visual.ScrapedMedia, func(), error)) {
	post, cleanup, err := fetch(rawURL)
	if err != nil {
		log.Printf("%s download failed: chat_id=%d message_id=%d: %v", platform, message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	defer cleanup()
	if len(post.Items) == 0 {
		if post.Text == "" {
			log.Printf("%s post has no media or text: chat_id=%d message_id=%d", platform, message.Chat.ID, message.MessageID)
			failMediaStatus(bot, message, statusID)
			return
		}
		editStatusHTML(bot, message.Chat.ID, statusID, helpers.TextPostQuote(post.Text))
		log.Printf("%s text sent: chat_id=%d message_id=%d", platform, message.Chat.ID, message.MessageID)
		return
	}
	if err := deliverMediaFiles(bot, message, statusID, post.Items, captionAbove(helpers.MediaCaption(post.Text))); err != nil {
		log.Printf("%s media send failed: chat_id=%d message_id=%d: %v", platform, message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	log.Printf("%s media sent: count=%d has_caption=%t chat_id=%d message_id=%d", platform, len(post.Items), post.Text != "", message.Chat.ID, message.MessageID)
}

// handleRedditMedia sends the images and videos of a Reddit post, or its
// title and text if it has none.
func handleRedditMedia(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, rawURL string) {
	media, text, err := visual.RedditMedia(rawURL)
	if err != nil {
		log.Printf("Reddit media resolution failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		if errors.Is(err, visual.ErrRedditRateLimited) {
			editStatus(bot, message.Chat.ID, statusID, "⏳ Reddit тимчасово обмежив запити. Спробуйте за кілька хвилин 😕")
			return
		}
		failMediaStatus(bot, message, statusID)
		return
	}
	items := make([]urlMediaItem, len(media))
	for i, item := range media {
		items[i] = urlMediaItem(item)
	}
	sendURLMediaPost(bot, message, statusID, urlMediaPost{
		platform: "Reddit",
		items:    items,
		title:    text.Title,
		text:     text.Body,
		// Reddit keeps video and audio apart, so yt-dlp downloads and joins them,
		// from the video's playlist when known, else from the post.
		downloadVideo: func(item urlMediaItem) (string, func(), error) {
			if visual.IsRedditVideoPlaylist(item.URL) {
				return visual.RedditPlaylistVideo(item.URL)
			}
			return visual.RedditVideo(rawURL)
		},
	})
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
	if err := deliverLocalVideo(bot, message, statusID, filePath, captionBelow(helpers.MediaCaption(title))); err != nil {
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
			if err := deliverLocalVideo(bot, message, statusID, filePath, captionBelow(helpers.MediaCaption(description))); err != nil {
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
	if err := deliverMediaFiles(bot, message, statusID, photos, captionBelow(helpers.MediaCaption(description))); err != nil {
		log.Printf("TikTok photo send failed: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		failMediaStatus(bot, message, statusID)
		return
	}
	log.Printf("TikTok photos sent: count=%d chat_id=%d message_id=%d", len(photos), message.Chat.ID, message.MessageID)
}
