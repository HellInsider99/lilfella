package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"lilfella/helpers"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// deliverToStatus shows media in place of the status message. If Telegram
// refuses the edit, it sends the media as a new message with send and then
// deletes the status message, so the media is never lost.
func deliverToStatus(bot *tgbotapi.BotAPI, chatID int64, statusID int, media interface{}, send func() error) error {
	return deliverByEdit(bot, chatID, statusID, func() error {
		return editStatusMedia(bot, chatID, statusID, media)
	}, send)
}

// deliverByEdit is deliverToStatus with the edit given as a function, for
// media the library can't edit in correctly.
func deliverByEdit(bot *tgbotapi.BotAPI, chatID int64, statusID int, edit, send func() error) error {
	err := edit()
	if err == nil {
		log.Printf("status message edited into media: chat_id=%d status_message_id=%d", chatID, statusID)
		return nil
	}
	log.Printf("failed to edit status message into media; sending a new message: chat_id=%d status_message_id=%d: %v", chatID, statusID, err)
	if err := send(); err != nil {
		return err
	}
	deleteMessage(bot, chatID, statusID)
	return nil
}

// deliverPhotoURL shows one photo, by URL, in place of the status message.
func deliverPhotoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, photoURL, captionHTML string) error {
	photo := tgbotapi.NewInputMediaPhoto(tgbotapi.FileURL(photoURL))
	setInputMediaCaption(&photo.BaseInputMedia, captionHTML)
	return deliverToStatus(bot, message.Chat.ID, statusID, photo, func() error {
		return sendPhotoURLs(bot, message, []string{photoURL}, captionHTML)
	})
}

// deliverVideoURL shows one video, by URL, in place of the status message.
func deliverVideoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, videoURL, captionHTML string) error {
	video := tgbotapi.NewInputMediaVideo(tgbotapi.FileURL(videoURL))
	setInputMediaCaption(&video.BaseInputMedia, captionHTML)
	video.SupportsStreaming = true
	return deliverToStatus(bot, message.Chat.ID, statusID, video, func() error {
		return sendVideoURL(bot, message, videoURL, captionHTML)
	})
}

// deliverAnimationURL sends one GIF, by URL, and then deletes the status
// message. Unlike photos and videos, it can't replace the status message:
// the Telegram library this bot uses can't edit a message into an animation.
func deliverAnimationURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, animationURL, captionHTML string) error {
	if err := sendAnimationURL(bot, message, animationURL, captionHTML); err != nil {
		return err
	}
	deleteMessage(bot, message.Chat.ID, statusID)
	return nil
}

// deliverLocalVideo shows a downloaded video in place of the status message.
func deliverLocalVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, filePath, captionHTML string) error {
	video := prepareLocalVideo(message, filePath)
	defer video.cleanup()
	return deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		return editStatusVideo(bot, message.Chat.ID, statusID, video, captionHTML)
	}, func() error {
		return sendPreparedVideo(bot, message, video, captionHTML)
	})
}

// deliverMediaFiles shows a single downloaded item in place of the status
// message. Several items can't fit in one message, so they are sent as albums
// and the status message is deleted.
func deliverMediaFiles(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, media []helpers.MediaFile, captionHTML string) error {
	if len(media) != 1 {
		if err := sendMediaFiles(bot, message, media, captionHTML); err != nil {
			return err
		}
		deleteMessage(bot, message.Chat.ID, statusID)
		return nil
	}

	item := media[0]
	if item.Type != helpers.MediaImage {
		return deliverLocalVideo(bot, message, statusID, item.Path, captionHTML)
	}
	photo := tgbotapi.NewInputMediaPhoto(tgbotapi.FilePath(item.Path))
	setInputMediaCaption(&photo.BaseInputMedia, captionHTML)
	return deliverToStatus(bot, message.Chat.ID, statusID, photo, func() error {
		return sendMediaFiles(bot, message, media, captionHTML)
	})
}

// setInputMediaCaption sets captionHTML, if not empty, with HTML parse mode.
func setInputMediaCaption(media *tgbotapi.BaseInputMedia, captionHTML string) {
	if captionHTML == "" {
		return
	}
	media.Caption = captionHTML
	media.ParseMode = tgbotapi.ModeHTML
}

// probeLocalVideo reads a local video's display size and duration. If ffprobe
// fails, it logs why and returns zeros, and the video is sent without them.
func probeLocalVideo(message *tgbotapi.Message, filePath string) helpers.VideoInfo {
	info, err := helpers.ProbeVideo(filePath)
	if err != nil {
		log.Printf("video info unavailable; sending without width and height: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
	}
	return info
}

// localVideo is a downloaded video ready to upload: its display size and
// duration (zeros when unknown) and a generated thumbnail ("" when none).
type localVideo struct {
	path          string
	thumbnailPath string
	info          helpers.VideoInfo
	cleanup       func()
}

// prepareLocalVideo probes filePath and generates its thumbnail. If either
// fails, it logs why and the video is sent without it. The caller must call
// cleanup once the video is sent.
func prepareLocalVideo(message *tgbotapi.Message, filePath string) localVideo {
	video := localVideo{path: filePath, info: probeLocalVideo(message, filePath), cleanup: func() {}}
	thumbnailPath, cleanupThumbnail, err := helpers.VideoThumbnail(filePath)
	if err != nil {
		log.Printf("video thumbnail generation failed; sending without custom thumbnail: chat_id=%d message_id=%d: %v", message.Chat.ID, message.MessageID, err)
		return video
	}
	video.thumbnailPath, video.cleanup = thumbnailPath, cleanupThumbnail
	return video
}

// inputMedia returns v as an InputMediaVideo, with the video uploaded under
// name and its thumbnail under name+"_thumbnail", and the files to upload.
//
// It is built here rather than with tgbotapi.InputMediaVideo: v5.5.1 points
// the thumbnail at "attach://file-N-thumb" but uploads it as "file-N", so
// Telegram never receives it. Android then shows no preview for any video too
// large to download automatically (10 MB by default).
func (v localVideo) inputMedia(name, captionHTML string) (map[string]interface{}, []tgbotapi.RequestFile) {
	media := map[string]interface{}{
		"type":               "video",
		"media":              "attach://" + name,
		"supports_streaming": true,
	}
	files := []tgbotapi.RequestFile{{Name: name, Data: tgbotapi.FilePath(v.path)}}
	if v.thumbnailPath != "" {
		thumbnailName := name + "_thumbnail"
		media["thumbnail"] = "attach://" + thumbnailName
		files = append(files, tgbotapi.RequestFile{Name: thumbnailName, Data: tgbotapi.FilePath(v.thumbnailPath)})
	}
	addVideoInfo(media, v.info)
	if captionHTML != "" {
		media["caption"] = captionHTML
		media["parse_mode"] = tgbotapi.ModeHTML
	}
	return media, files
}

// addVideoInfo sets info's non-zero width, height and duration on media.
func addVideoInfo(media map[string]interface{}, info helpers.VideoInfo) {
	if info.Width > 0 {
		media["width"] = info.Width
	}
	if info.Height > 0 {
		media["height"] = info.Height
	}
	if info.Duration > 0 {
		media["duration"] = info.Duration
	}
}

// editStatusVideo turns the status message into video, with its thumbnail.
func editStatusVideo(bot *tgbotapi.BotAPI, chatID int64, statusID int, video localVideo, captionHTML string) error {
	if statusID == 0 {
		return fmt.Errorf("no status message to edit")
	}
	media, files := video.inputMedia("video", captionHTML)
	params := tgbotapi.Params{
		"chat_id":    strconv.FormatInt(chatID, 10),
		"message_id": strconv.Itoa(statusID),
	}
	if err := params.AddInterface("media", media); err != nil {
		return fmt.Errorf("encode video media: %w", err)
	}
	_, err := bot.UploadFiles("editMessageMedia", params, files)
	return err
}

// sendVideoURL sends a video by URL as a reply; captionHTML, if not empty, is
// sent with HTML parse mode.
func sendVideoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, videoURL, captionHTML string) error {
	video := tgbotapi.NewVideo(message.Chat.ID, tgbotapi.FileURL(videoURL))
	if captionHTML != "" {
		video.Caption = captionHTML
		video.ParseMode = tgbotapi.ModeHTML
	}
	video.ReplyToMessageID = message.MessageID
	video.DisableNotification = true
	video.SupportsStreaming = true
	_, err := bot.Send(video)
	return err
}

// telegramAnimationURLLimit is the largest GIF, in bytes, that Telegram accepts
// when it downloads the file from a URL itself.
const telegramAnimationURLLimit = 20_000_000

// errGIFTooLarge means a GIF is over telegramAnimationURLLimit.
var errGIFTooLarge = errors.New("GIF is too large for Telegram")

// sendAnimationURL sends a GIF by URL as a reply. Telegram plays it on a loop
// without sound. GIFs can't go into albums, so each one is its own message.
// It returns errGIFTooLarge if the GIF is known to be over the size limit.
// captionHTML, if not empty, is sent with HTML parse mode.
func sendAnimationURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, animationURL, captionHTML string) error {
	// Telegram's own error for an oversized URL doesn't say the file was too big,
	// so the size is checked first. If the server doesn't report it, try anyway.
	if size, ok := helpers.RemoteFileSize(animationURL); ok && size > telegramAnimationURLLimit {
		return fmt.Errorf("%w: %.1f MB (limit: 20 MB)", errGIFTooLarge, float64(size)/1_000_000)
	}
	animation := tgbotapi.NewAnimation(message.Chat.ID, tgbotapi.FileURL(animationURL))
	if captionHTML != "" {
		animation.Caption = captionHTML
		animation.ParseMode = tgbotapi.ModeHTML
	}
	animation.ReplyToMessageID = message.MessageID
	animation.DisableNotification = true
	_, err := bot.Send(animation)
	return err
}

// sendLocalVideo sends a local video as a reply, with its size, duration and a
// generated thumbnail when possible; captionHTML, if not empty, is sent with
// HTML parse mode.
func sendLocalVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, filePath, captionHTML string) error {
	video := prepareLocalVideo(message, filePath)
	defer video.cleanup()
	return sendPreparedVideo(bot, message, video, captionHTML)
}

// sendPreparedVideo sends video as a reply.
//
// The library's VideoConfig has no width or height fields, so the sendVideo
// request is built here and uploaded with UploadFiles. Without them, Telegram's
// iOS and macOS apps can show a vertical video squeezed into a square.
func sendPreparedVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, video localVideo, captionHTML string) error {
	params := tgbotapi.Params{"chat_id": strconv.FormatInt(message.Chat.ID, 10)}
	params.AddNonZero("reply_to_message_id", message.MessageID)
	params.AddBool("disable_notification", true)
	params.AddBool("supports_streaming", true)
	params.AddNonZero("width", video.info.Width)
	params.AddNonZero("height", video.info.Height)
	params.AddNonZero("duration", video.info.Duration)
	if captionHTML != "" {
		params.AddNonEmpty("caption", captionHTML)
		params.AddNonEmpty("parse_mode", tgbotapi.ModeHTML)
	}

	files := []tgbotapi.RequestFile{{Name: "video", Data: tgbotapi.FilePath(video.path)}}
	if video.thumbnailPath != "" {
		files = append(files, tgbotapi.RequestFile{Name: "thumbnail", Data: tgbotapi.FilePath(video.thumbnailPath)})
	}

	_, err := bot.UploadFiles("sendVideo", params, files)
	return err
}

// sendPhotoURLs sends photos by URL in order, grouped into albums of up to
// helpers.MediaGroupLimit. A group with a single photo (an album needs at least
// two) is sent as a regular photo message. An empty list sends nothing.
// captionHTML, if not empty, goes under the first message.
func sendPhotoURLs(bot *tgbotapi.BotAPI, message *tgbotapi.Message, urls []string, captionHTML string) error {
	for groupIndex, group := range helpers.ChunkSlice(urls, helpers.MediaGroupLimit) {
		caption := ""
		if groupIndex == 0 {
			caption = captionHTML
		}
		if len(group) == 1 {
			photo := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FileURL(group[0]))
			if caption != "" {
				photo.Caption = caption
				photo.ParseMode = tgbotapi.ModeHTML
			}
			photo.ReplyToMessageID = message.MessageID
			photo.DisableNotification = true
			if _, err := bot.Send(photo); err != nil {
				return fmt.Errorf("send photo: %w", err)
			}
			continue
		}

		files := make([]interface{}, 0, len(group))
		for i, photoURL := range group {
			photo := tgbotapi.NewInputMediaPhoto(tgbotapi.FileURL(photoURL))
			if i == 0 && caption != "" {
				photo.Caption = caption
				photo.ParseMode = tgbotapi.ModeHTML
			}
			files = append(files, photo)
		}
		album := tgbotapi.NewMediaGroup(message.Chat.ID, files)
		album.ReplyToMessageID = message.MessageID
		album.DisableNotification = true
		if _, err := bot.SendMediaGroup(album); err != nil {
			return fmt.Errorf("send album of %d photos: %w", len(group), err)
		}
	}
	return nil
}

// sendMediaFiles sends downloaded media in post order, grouped into albums of up
// to helpers.MediaGroupLimit items. A group with a single item (an album needs
// at least two) is sent as a regular photo or video message. captionHTML, if
// not empty, is attached to the first item, so it shows under the first message.
func sendMediaFiles(bot *tgbotapi.BotAPI, message *tgbotapi.Message, media []helpers.MediaFile, captionHTML string) error {
	for groupIndex, group := range helpers.ChunkSlice(media, helpers.MediaGroupLimit) {
		caption := ""
		if groupIndex == 0 {
			caption = captionHTML
		}
		if len(group) == 1 {
			item := group[0]
			if item.Type == helpers.MediaImage {
				photo := tgbotapi.NewPhoto(message.Chat.ID, tgbotapi.FilePath(item.Path))
				if caption != "" {
					photo.Caption = caption
					photo.ParseMode = tgbotapi.ModeHTML
				}
				photo.ReplyToMessageID = message.MessageID
				photo.DisableNotification = true
				if _, err := bot.Send(photo); err != nil {
					return fmt.Errorf("send photo: %w", err)
				}
				continue
			}
			if err := sendLocalVideo(bot, message, item.Path, caption); err != nil {
				return fmt.Errorf("send video: %w", err)
			}
			continue
		}

		if err := sendMediaFileAlbum(bot, message, group, caption); err != nil {
			return err
		}
	}
	return nil
}

// sendMediaFileAlbum sends group as one album. captionHTML, if not empty, goes
// on the first item; Telegram shows it under the album.
//
// The sendMediaGroup request is built here so that video thumbnails reach
// Telegram; see localVideo.inputMedia.
func sendMediaFileAlbum(bot *tgbotapi.BotAPI, message *tgbotapi.Message, group []helpers.MediaFile, captionHTML string) error {
	media := make([]map[string]interface{}, 0, len(group))
	var files []tgbotapi.RequestFile
	for i, item := range group {
		caption := ""
		if i == 0 {
			caption = captionHTML
		}
		name := fmt.Sprintf("file%d", i)

		if item.Type == helpers.MediaImage {
			photo := map[string]interface{}{"type": "photo", "media": "attach://" + name}
			if caption != "" {
				photo["caption"] = caption
				photo["parse_mode"] = tgbotapi.ModeHTML
			}
			media = append(media, photo)
			files = append(files, tgbotapi.RequestFile{Name: name, Data: tgbotapi.FilePath(item.Path)})
			continue
		}

		video := prepareLocalVideo(message, item.Path)
		defer video.cleanup()
		videoMedia, videoFiles := video.inputMedia(name, caption)
		media = append(media, videoMedia)
		files = append(files, videoFiles...)
	}

	params := tgbotapi.Params{"chat_id": strconv.FormatInt(message.Chat.ID, 10)}
	params.AddNonZero("reply_to_message_id", message.MessageID)
	params.AddBool("disable_notification", true)
	if err := params.AddInterface("media", media); err != nil {
		return fmt.Errorf("encode album media: %w", err)
	}
	if _, err := bot.UploadFiles("sendMediaGroup", params, files); err != nil {
		return fmt.Errorf("send album of %d items: %w", len(group), err)
	}
	return nil
}

func sendReply(bot *tgbotapi.BotAPI, message *tgbotapi.Message, text string) {
	if _, err := bot.Send(tgbotapi.NewMessage(message.Chat.ID, text)); err != nil {
		log.Printf("failed to send reply: %v", err)
		return
	}
	log.Printf("reply sent: chat_id=%d message_id=%d", message.Chat.ID, message.MessageID)
}
