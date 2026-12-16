package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"lilfella/helpers"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// mediaCaption is the caption of a media message: HTML text (sent with HTML
// parse mode) and whether Telegram shows it above the media instead of below.
// The zero value is no caption.
type mediaCaption struct {
	html  string
	above bool
}

// captionBelow puts captionHTML under the media, as Instagram and TikTok do.
func captionBelow(captionHTML string) mediaCaption {
	return mediaCaption{html: captionHTML}
}

// captionAbove puts captionHTML over the media, as X/Twitter, Reddit and
// Bluesky show a post's text before its pictures. Telegram apps older than
// mid-2024 ignore this and show it below.
func captionAbove(captionHTML string) mediaCaption {
	return mediaCaption{html: captionHTML, above: true}
}

// addTo sets the caption on a send request's params.
//
// The library this bot uses (go-telegram-bot-api v5.5.1) predates
// show_caption_above_media (Bot API 7.3), so every request that can carry a
// caption is built here rather than with the library's config types.
func (c mediaCaption) addTo(params tgbotapi.Params) {
	if c.html == "" {
		return
	}
	params["caption"] = c.html
	params["parse_mode"] = tgbotapi.ModeHTML
	if c.above {
		params.AddBool("show_caption_above_media", true)
	}
}

// addToMedia sets the caption on an InputMedia object.
func (c mediaCaption) addToMedia(media map[string]interface{}) {
	if c.html == "" {
		return
	}
	media["caption"] = c.html
	media["parse_mode"] = tgbotapi.ModeHTML
	if c.above {
		media["show_caption_above_media"] = true
	}
}

// addAlbumItemPosition marks an album item other than the captioned first one.
// Telegram refuses an album unless every item has the same
// show_caption_above_media value as the first.
func (c mediaCaption) addAlbumItemPosition(media map[string]interface{}) {
	if c.html != "" && c.above {
		media["show_caption_above_media"] = true
	}
}

// replyParams starts the params of a silent media reply to message.
func replyParams(message *tgbotapi.Message) tgbotapi.Params {
	params := tgbotapi.Params{"chat_id": strconv.FormatInt(message.Chat.ID, 10)}
	params.AddNonZero("reply_to_message_id", message.MessageID)
	params.AddBool("disable_notification", true)
	return params
}

// sendRequest calls a Bot API method, uploading files if there are any.
func sendRequest(bot *tgbotapi.BotAPI, method string, params tgbotapi.Params, files []tgbotapi.RequestFile) error {
	if len(files) == 0 {
		_, err := bot.MakeRequest(method, params)
		return err
	}
	_, err := bot.UploadFiles(method, params, files)
	return err
}

// editStatusInto turns the status message into one photo or video, given as
// an InputMedia object and the files it attaches (none for a URL).
func editStatusInto(bot *tgbotapi.BotAPI, chatID int64, statusID int, media map[string]interface{}, files []tgbotapi.RequestFile) error {
	if statusID == 0 {
		return fmt.Errorf("no status message to edit")
	}
	params := tgbotapi.Params{
		"chat_id":    strconv.FormatInt(chatID, 10),
		"message_id": strconv.Itoa(statusID),
	}
	if err := params.AddInterface("media", media); err != nil {
		return fmt.Errorf("encode %v media: %w", media["type"], err)
	}
	return sendRequest(bot, "editMessageMedia", params, files)
}

// deliverByEdit shows media in place of the status message with edit. If
// Telegram refuses the edit, it sends the media as a new message with send and
// then deletes the status message, so the media is never lost.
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
func deliverPhotoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, photoURL string, caption mediaCaption) error {
	photo := map[string]interface{}{"type": "photo", "media": photoURL}
	caption.addToMedia(photo)
	return deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		return editStatusInto(bot, message.Chat.ID, statusID, photo, nil)
	}, func() error {
		return sendPhotoURLs(bot, message, []string{photoURL}, caption)
	})
}

// deliverVideoURL shows one video, by URL, in place of the status message.
func deliverVideoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, videoURL string, caption mediaCaption) error {
	video := map[string]interface{}{"type": "video", "media": videoURL, "supports_streaming": true}
	caption.addToMedia(video)
	return deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		return editStatusInto(bot, message.Chat.ID, statusID, video, nil)
	}, func() error {
		return sendVideoURL(bot, message, videoURL, caption)
	})
}

// deliverAnimationURL sends one GIF, by URL, and then deletes the status
// message. Unlike photos and videos, it can't replace the status message:
// Telegram does not edit a text message into an animation.
func deliverAnimationURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, animationURL string, caption mediaCaption) error {
	if err := sendAnimationURL(bot, message, animationURL, caption); err != nil {
		return err
	}
	deleteMessage(bot, message.Chat.ID, statusID)
	return nil
}

// deliverLocalVideo shows a downloaded video in place of the status message.
func deliverLocalVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, filePath string, caption mediaCaption) error {
	video := prepareLocalVideo(message, filePath)
	defer video.cleanup()
	return deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		media, files := video.inputMedia("video", caption)
		return editStatusInto(bot, message.Chat.ID, statusID, media, files)
	}, func() error {
		return sendPreparedVideo(bot, message, video, caption)
	})
}

// deliverMediaFiles shows a single downloaded item in place of the status
// message. Several items can't fit in one message, so they are sent as albums
// and the status message is deleted.
func deliverMediaFiles(bot *tgbotapi.BotAPI, message *tgbotapi.Message, statusID int, media []helpers.MediaFile, caption mediaCaption) error {
	if len(media) != 1 {
		if err := sendMediaFiles(bot, message, media, caption); err != nil {
			return err
		}
		deleteMessage(bot, message.Chat.ID, statusID)
		return nil
	}

	item := media[0]
	if item.Type != helpers.MediaImage {
		return deliverLocalVideo(bot, message, statusID, item.Path, caption)
	}
	photo := map[string]interface{}{"type": "photo", "media": "attach://photo"}
	caption.addToMedia(photo)
	return deliverByEdit(bot, message.Chat.ID, statusID, func() error {
		return editStatusInto(bot, message.Chat.ID, statusID, photo,
			[]tgbotapi.RequestFile{{Name: "photo", Data: tgbotapi.FilePath(item.Path)}})
	}, func() error {
		return sendMediaFiles(bot, message, media, caption)
	})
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
func (v localVideo) inputMedia(name string, caption mediaCaption) (map[string]interface{}, []tgbotapi.RequestFile) {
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
	caption.addToMedia(media)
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

// sendVideoURL sends a video by URL as a reply.
func sendVideoURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, videoURL string, caption mediaCaption) error {
	params := replyParams(message)
	params["video"] = videoURL
	params.AddBool("supports_streaming", true)
	caption.addTo(params)
	return sendRequest(bot, "sendVideo", params, nil)
}

// telegramAnimationURLLimit is the largest GIF, in bytes, that Telegram accepts
// when it downloads the file from a URL itself.
const telegramAnimationURLLimit = 20_000_000

// errGIFTooLarge means a GIF is over telegramAnimationURLLimit.
var errGIFTooLarge = errors.New("GIF is too large for Telegram")

// sendAnimationURL sends a GIF by URL as a reply. Telegram plays it on a loop
// without sound. GIFs can't go into albums, so each one is its own message.
// It returns errGIFTooLarge if the GIF is known to be over the size limit.
func sendAnimationURL(bot *tgbotapi.BotAPI, message *tgbotapi.Message, animationURL string, caption mediaCaption) error {
	// Telegram's own error for an oversized URL doesn't say the file was too big,
	// so the size is checked first. If the server doesn't report it, try anyway.
	if size, ok := helpers.RemoteFileSize(animationURL); ok && size > telegramAnimationURLLimit {
		return fmt.Errorf("%w: %.1f MB (limit: 20 MB)", errGIFTooLarge, float64(size)/1_000_000)
	}
	params := replyParams(message)
	params["animation"] = animationURL
	caption.addTo(params)
	return sendRequest(bot, "sendAnimation", params, nil)
}

// sendLocalVideo sends a local video as a reply, with its size, duration and a
// generated thumbnail when possible.
func sendLocalVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, filePath string, caption mediaCaption) error {
	video := prepareLocalVideo(message, filePath)
	defer video.cleanup()
	return sendPreparedVideo(bot, message, video, caption)
}

// sendPreparedVideo sends video as a reply.
//
// The library's VideoConfig has no width or height fields, so the sendVideo
// request is built here and uploaded with UploadFiles. Without them, Telegram's
// iOS and macOS apps can show a vertical video squeezed into a square.
func sendPreparedVideo(bot *tgbotapi.BotAPI, message *tgbotapi.Message, video localVideo, caption mediaCaption) error {
	params := replyParams(message)
	params.AddBool("supports_streaming", true)
	params.AddNonZero("width", video.info.Width)
	params.AddNonZero("height", video.info.Height)
	params.AddNonZero("duration", video.info.Duration)
	caption.addTo(params)

	files := []tgbotapi.RequestFile{{Name: "video", Data: tgbotapi.FilePath(video.path)}}
	if video.thumbnailPath != "" {
		files = append(files, tgbotapi.RequestFile{Name: "thumbnail", Data: tgbotapi.FilePath(video.thumbnailPath)})
	}

	return sendRequest(bot, "sendVideo", params, files)
}

// sendPhotoURLs sends photos by URL in order, grouped into albums of up to
// helpers.MediaGroupLimit. A group with a single photo (an album needs at least
// two) is sent as a regular photo message. An empty list sends nothing.
// caption goes on the first message.
func sendPhotoURLs(bot *tgbotapi.BotAPI, message *tgbotapi.Message, urls []string, caption mediaCaption) error {
	for groupIndex, group := range helpers.ChunkSlice(urls, helpers.MediaGroupLimit) {
		groupCaption := mediaCaption{}
		if groupIndex == 0 {
			groupCaption = caption
		}
		params := replyParams(message)
		if len(group) == 1 {
			params["photo"] = group[0]
			groupCaption.addTo(params)
			if err := sendRequest(bot, "sendPhoto", params, nil); err != nil {
				return fmt.Errorf("send photo: %w", err)
			}
			continue
		}

		media := make([]map[string]interface{}, 0, len(group))
		for i, photoURL := range group {
			photo := map[string]interface{}{"type": "photo", "media": photoURL}
			if i == 0 {
				groupCaption.addToMedia(photo)
			} else {
				groupCaption.addAlbumItemPosition(photo)
			}
			media = append(media, photo)
		}
		if err := params.AddInterface("media", media); err != nil {
			return fmt.Errorf("encode album media: %w", err)
		}
		if err := sendRequest(bot, "sendMediaGroup", params, nil); err != nil {
			return fmt.Errorf("send album of %d photos: %w", len(group), err)
		}
	}
	return nil
}

// sendMediaFiles sends downloaded media in post order, grouped into albums of up
// to helpers.MediaGroupLimit items. A group with a single item (an album needs
// at least two) is sent as a regular photo or video message. caption is
// attached to the first item, so it shows with the first message.
func sendMediaFiles(bot *tgbotapi.BotAPI, message *tgbotapi.Message, media []helpers.MediaFile, caption mediaCaption) error {
	for groupIndex, group := range helpers.ChunkSlice(media, helpers.MediaGroupLimit) {
		groupCaption := mediaCaption{}
		if groupIndex == 0 {
			groupCaption = caption
		}
		if len(group) == 1 {
			item := group[0]
			if item.Type == helpers.MediaImage {
				params := replyParams(message)
				groupCaption.addTo(params)
				files := []tgbotapi.RequestFile{{Name: "photo", Data: tgbotapi.FilePath(item.Path)}}
				if err := sendRequest(bot, "sendPhoto", params, files); err != nil {
					return fmt.Errorf("send photo: %w", err)
				}
				continue
			}
			if err := sendLocalVideo(bot, message, item.Path, groupCaption); err != nil {
				return fmt.Errorf("send video: %w", err)
			}
			continue
		}

		if err := sendMediaFileAlbum(bot, message, group, groupCaption); err != nil {
			return err
		}
	}
	return nil
}

// sendMediaFileAlbum sends group as one album. caption goes on the first item;
// Telegram shows it as the album's caption.
//
// The sendMediaGroup request is built here so that video thumbnails reach
// Telegram; see localVideo.inputMedia.
func sendMediaFileAlbum(bot *tgbotapi.BotAPI, message *tgbotapi.Message, group []helpers.MediaFile, caption mediaCaption) error {
	media := make([]map[string]interface{}, 0, len(group))
	var files []tgbotapi.RequestFile
	for i, item := range group {
		itemCaption := mediaCaption{}
		if i == 0 {
			itemCaption = caption
		}
		name := fmt.Sprintf("file%d", i)

		if item.Type == helpers.MediaImage {
			photo := map[string]interface{}{"type": "photo", "media": "attach://" + name}
			itemCaption.addToMedia(photo)
			if i > 0 {
				caption.addAlbumItemPosition(photo)
			}
			media = append(media, photo)
			files = append(files, tgbotapi.RequestFile{Name: name, Data: tgbotapi.FilePath(item.Path)})
			continue
		}

		video := prepareLocalVideo(message, item.Path)
		defer video.cleanup()
		videoMedia, videoFiles := video.inputMedia(name, itemCaption)
		if i > 0 {
			caption.addAlbumItemPosition(videoMedia)
		}
		media = append(media, videoMedia)
		files = append(files, videoFiles...)
	}

	params := replyParams(message)
	if err := params.AddInterface("media", media); err != nil {
		return fmt.Errorf("encode album media: %w", err)
	}
	if err := sendRequest(bot, "sendMediaGroup", params, files); err != nil {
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
