package main

import (
	"fmt"
	"html"
	"log"
	"strings"

	"lilfella/downloader/audio"
	"lilfella/helpers"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func findSourcePlatform(text string, platforms []audio.Platform) (audio.Platform, bool) {
	for _, platform := range platforms {
		if _, ok := platform.ExtractURL(text); ok {
			return platform, true
		}
	}
	return nil, false
}

// musicLinkChecker is a Platform whose links can point at things other than
// music: a YouTube link can be any video.
type musicLinkChecker interface {
	IsMusicURL(rawURL string) (bool, error)
}

// isMusicLink reports whether sourceURL is worth matching as a track. Links of
// platforms that only hold music always are. When the link is not music, or
// the check fails, the bot stays silent in groups and replies in private chats.
func isMusicLink(bot *tgbotapi.BotAPI, message *tgbotapi.Message, source audio.Platform, sourceURL string, isGroup bool) bool {
	checker, ok := source.(musicLinkChecker)
	if !ok {
		return true
	}
	isMusic, err := checker.IsMusicURL(sourceURL)
	if err != nil {
		log.Printf("music link check failed: platform=%q chat_id=%d message_id=%d: %v", source.Name(), message.Chat.ID, message.MessageID, err)
		if !isGroup {
			sendReply(bot, message, "❌ Не вдалося прочитати трек 😕")
		}
		return false
	}
	if !isMusic {
		log.Printf("link is not music, skipped: platform=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)
		if !isGroup {
			sendReply(bot, message, "❌ Схоже, це відео, а не трек 😕")
		}
		return false
	}
	return true
}

func handleMessage(bot *tgbotapi.BotAPI, message *tgbotapi.Message, platforms []audio.Platform, isGroup bool) {
	log.Printf("music link processing started: chat_id=%d message_id=%d group=%t", message.Chat.ID, message.MessageID, isGroup)
	source, ok := findSourcePlatform(message.Text, platforms)
	if !ok {
		log.Printf("no supported music link found: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
		if !isGroup {
			sendReply(bot, message, "❌ Не знайшов підтримуваного музичного посилання 😕")
		}
		return
	}
	log.Printf("music source identified: platform=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)

	sourceURL, _ := source.ExtractURL(message.Text)
	if !isMusicLink(bot, message, source, sourceURL, isGroup) {
		return
	}
	status := tgbotapi.NewMessage(message.Chat.ID, "⏳ Посилання отримано. Визначаю трек...")
	status.DisableNotification = true
	if isGroup {
		status.ReplyToMessageID = message.MessageID
	}
	statusMessage, err := bot.Send(status)
	if err != nil {
		log.Printf("failed to send status message: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		return
	}

	log.Printf("track lookup started: platform=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)
	track, err := source.TrackFromURL(sourceURL)
	if err != nil {
		log.Printf("track lookup failed: platform=%q chat_id=%d message_id=%d: %v", source.Name(), message.Chat.ID, message.MessageID, err)
		editStatus(bot, message.Chat.ID, statusMessage.MessageID, "❌ Не вдалося прочитати трек 😕")
		return
	}
	log.Printf("track identified: platform=%q artist=%q title=%q chat_id=%d message_id=%d", source.Name(), track.Artist, track.Title, message.Chat.ID, message.MessageID)
	cleanTitle := audio.CleanTrackTitle(track.Title)
	cleanArtist := audio.SanitizeSearchArtist(audio.CleanArtistName(track.Artist))
	if cleanTitle == "" {
		log.Printf("track title is empty after cleanup: platform=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)
		editStatus(bot, message.Chat.ID, statusMessage.MessageID, "❌ Не вдалося визначити назву або автора треку 😕")
		return
	}
	searchTrack := track
	searchTrack.Title = cleanTitle
	searchTrack.Artist = cleanArtist
	searchTrack.SourcePlatform = source.Name()

	links := make([]string, 0, len(platforms)-1)
	youtubeAudioURL := ""
	for _, target := range platforms {
		if target == source {
			continue
		}

		editStatus(bot, message.Chat.ID, statusMessage.MessageID, fmt.Sprintf("⏳ Шукаю трек у %s...", target.Name()))
		log.Printf("platform search started: target=%q artist=%q title=%q chat_id=%d message_id=%d", target.Name(), searchTrack.Artist, searchTrack.Title, message.Chat.ID, message.MessageID)
		targetURL, searchErr := target.SearchTrack(searchTrack)
		if searchErr == nil {
			log.Printf("platform search succeeded: target=%q chat_id=%d message_id=%d", target.Name(), message.Chat.ID, message.MessageID)
			links = append(links, fmt.Sprintf("<a href=\"%s\">%s</a>", html.EscapeString(targetURL), html.EscapeString(target.Name())))
			if target.Name() == audio.YouTubeMusicName {
				youtubeAudioURL = targetURL
			}
		} else {
			log.Printf("platform search failed: target=%q artist=%q title=%q chat_id=%d message_id=%d: %v", target.Name(), searchTrack.Artist, searchTrack.Title, message.Chat.ID, message.MessageID, searchErr)
		}
	}

	hasMatches := len(links) > 0
	noMatchesText := "❌ Не вдалося знайти трек на інших платформах"
	if !isGroup {
		noMatchesText += ": " + strings.TrimSpace(track.Title)
	}
	if !hasMatches {
		log.Printf("no platform matches found: artist=%q title=%q chat_id=%d message_id=%d", track.Artist, track.Title, message.Chat.ID, message.MessageID)
		// A YouTube link still has its own audio to send, as some versions are
		// only on YouTube. Hour-long loops and mixes are not songs, so not those.
		if source.Name() != audio.YouTubeMusicName || track.DurationMs > audio.YouTubeMaxSongDurationMs {
			editStatus(bot, message.Chat.ID, statusMessage.MessageID, noMatchesText)
			return
		}
	}

	links = append(links, fmt.Sprintf("<a href=\"%s\">%s</a>", html.EscapeString(sourceURL), html.EscapeString(source.Name())))
	result := fmt.Sprintf("✅ <b>%s - %s</b>\n%s", html.EscapeString(strings.TrimSpace(track.Artist)), html.EscapeString(strings.TrimSpace(track.Title)), strings.Join(links, " | "))

	if source.Name() == audio.YouTubeMusicName {
		youtubeAudioURL = sourceURL
	}

	if youtubeAudioURL != "" {
		log.Printf("YouTube audio URL selected: source=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)
		editStatus(bot, message.Chat.ID, statusMessage.MessageID, "⏳ Завантажую аудіо...")
		if err := sendYouTubeAudio(bot, message, statusMessage.MessageID, youtubeAudioURL, track, result); err == nil {
			log.Printf("YouTube audio workflow completed: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
			return
		} else {
			log.Printf("YouTube audio workflow failed; sending text fallback: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		}
	} else {
		log.Printf("YouTube audio skipped: no YouTube Music result available: source=%q chat_id=%d message_id=%d", source.Name(), message.Chat.ID, message.MessageID)
	}

	if !hasMatches {
		editStatus(bot, message.Chat.ID, statusMessage.MessageID, noMatchesText)
		return
	}
	editStatusHTML(bot, message.Chat.ID, statusMessage.MessageID, result)
	log.Printf("music link processing completed with text result: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
}

// sendYouTubeAudio downloads the audio and shows it in place of the status
// message, falling back to a new reply if the edit fails.
func sendYouTubeAudio(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, youtubeURL string, track audio.Track, caption string) error {
	log.Printf("YouTube audio download started: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
	filePath, cleanup, err := audio.YouTubeAudioOrAlternative(youtubeURL, track)
	if err != nil {
		return fmt.Errorf("YouTube audio download failed: %w", err)
	}
	defer cleanup()
	log.Printf("YouTube audio download completed: path=%q chat_id=%d message_id=%d", filePath, message.Chat.ID, message.MessageID)

	title := strings.TrimSpace(track.Title)
	artist := strings.TrimSpace(track.Artist)

	thumbnailPath, embedPath := "", ""
	videoID, err := audio.ExtractYouTubeVideoID(youtubeURL)
	if err != nil {
		log.Printf("YouTube audio cover skipped: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
	} else if cover, cleanupCover, coverErr := audio.YouTubeAudioCover(videoID); coverErr != nil {
		log.Printf("YouTube audio cover unavailable; sending without it: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, coverErr)
	} else {
		defer cleanupCover()
		thumbnailPath, embedPath = cover.ThumbnailPath, cover.EmbedPath
	}
	if err := helpers.EmbedAudioCover(filePath, embedPath, artist, title); err != nil {
		log.Printf("YouTube audio tags not embedded; sending the file as downloaded: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
	}

	audioMessage := tgbotapi.NewAudio(message.Chat.ID, tgbotapi.FilePath(filePath))
	audioMessage.ReplyToMessageID = message.MessageID
	audioMessage.DisableNotification = true
	audioMessage.Caption = caption
	audioMessage.ParseMode = tgbotapi.ModeHTML
	audioMessage.Title = title
	audioMessage.Performer = artist
	if thumbnailPath != "" {
		audioMessage.Thumb = tgbotapi.FilePath(thumbnailPath)
	}

	log.Printf("YouTube audio upload started: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
	err = deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		return editStatusAudio(bot, message.Chat.ID, statusID, filePath, thumbnailPath, caption, title, artist)
	}, func() error {
		_, err := bot.Send(audioMessage)
		return err
	})
	if err != nil {
		return fmt.Errorf("failed to send YouTube audio: %w", err)
	}
	log.Printf("YouTube audio upload completed: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
	return nil
}
