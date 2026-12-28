package visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"lilfella/helpers"
)

const (
	// instagramMusicDefaultLength is used when Instagram doesn't say how long
	// the selected part of the track is.
	instagramMusicDefaultLength = 30 * time.Second
	// instagramMusicMaxLength is the longest part Instagram lets a photo have.
	instagramMusicMaxLength = 90 * time.Second
	// instagramPhotoVideoMaxLength limits the video made from a photo with
	// music, even if the author selected a longer part.
	instagramPhotoVideoMaxLength = 30 * time.Second
)

// InstagramMusic is the music of a photo post: a link to the whole track, the
// part of it the author selected, and its names (empty if unknown).
type InstagramMusic struct {
	URL    string
	Title  string
	Artist string
	Start  time.Duration
	Length time.Duration
}

type instagramAudioAsset struct {
	URL             string  `json:"progressive_download_url"`
	DurationMS      int64   `json:"duration_in_ms"`
	HighlightStarts []int64 `json:"highlight_start_times_in_ms"`
	Muted           bool    `json:"should_mute_audio"`
	Title           string  `json:"title"`
	Artist          string  `json:"display_artist"`

	// Original sounds name these differently.
	OriginalTitle string `json:"original_audio_title"`
	Owner         *struct {
		Username string `json:"username"`
	} `json:"ig_artist"`
}

type instagramMusicInfo struct {
	Asset     *instagramAudioAsset `json:"music_asset_info"`
	Selection *struct {
		StartMS  *int64 `json:"audio_asset_start_time_in_ms"`
		LengthMS int64  `json:"overlap_duration_in_ms"`
		Muted    bool   `json:"should_mute_audio"`
	} `json:"music_consumption_info"`
}

// instagramMediaMusic is where a post keeps its music: photo posts under
// music_metadata, reels under clips_metadata.
type instagramMediaMusic struct {
	MusicMetadata *struct {
		MusicInfo     *instagramMusicInfo  `json:"music_info"`
		OriginalSound *instagramAudioAsset `json:"original_sound_info"`
	} `json:"music_metadata"`
	ClipsMetadata *struct {
		MusicInfo     *instagramMusicInfo  `json:"music_info"`
		OriginalSound *instagramAudioAsset `json:"original_sound_info"`
	} `json:"clips_metadata"`
}

// ParseInstagramMusic finds the post with the given shortcode in an Instagram
// API response and returns its music. It returns false if the post is not
// there, has no music, or its music is muted or has no link.
func ParseInstagramMusic(data []byte, shortcode string) (InstagramMusic, bool) {
	raw := findInstagramMedia(data, shortcode)
	if raw == nil {
		return InstagramMusic{}, false
	}
	var media instagramMediaMusic
	if json.Unmarshal(raw, &media) != nil {
		return InstagramMusic{}, false
	}
	if metadata := media.MusicMetadata; metadata != nil {
		if music, ok := selectInstagramMusic(metadata.MusicInfo, metadata.OriginalSound); ok {
			return music, true
		}
	}
	if metadata := media.ClipsMetadata; metadata != nil {
		return selectInstagramMusic(metadata.MusicInfo, metadata.OriginalSound)
	}
	return InstagramMusic{}, false
}

// findInstagramMedia returns the JSON object whose "code" is shortcode, at any
// depth: the logged-in and logged-out APIs wrap the post differently.
func findInstagramMedia(data json.RawMessage, shortcode string) json.RawMessage {
	var object map[string]json.RawMessage
	if json.Unmarshal(data, &object) == nil {
		var code string
		if json.Unmarshal(object["code"], &code) == nil && code == shortcode {
			return data
		}
		for _, value := range object {
			if found := findInstagramMedia(value, shortcode); found != nil {
				return found
			}
		}
		return nil
	}
	var list []json.RawMessage
	if json.Unmarshal(data, &list) == nil {
		for _, value := range list {
			if found := findInstagramMedia(value, shortcode); found != nil {
				return found
			}
		}
	}
	return nil
}

func selectInstagramMusic(info *instagramMusicInfo, original *instagramAudioAsset) (InstagramMusic, bool) {
	asset := original
	var startMS, lengthMS int64
	if info != nil && info.Asset != nil {
		asset = info.Asset
		// Without a selection, start where Instagram suggests.
		if len(asset.HighlightStarts) > 0 {
			startMS = asset.HighlightStarts[0]
		}
		if selection := info.Selection; selection != nil {
			if selection.Muted {
				return InstagramMusic{}, false
			}
			if selection.StartMS != nil {
				startMS = *selection.StartMS
			}
			lengthMS = selection.LengthMS
		}
	}
	if asset == nil || asset.Muted || !isMetaCDNURL(asset.URL) {
		return InstagramMusic{}, false
	}

	if startMS < 0 || (asset.DurationMS > 0 && startMS >= asset.DurationMS) {
		startMS = 0
	}
	if lengthMS <= 0 {
		lengthMS = instagramMusicDefaultLength.Milliseconds()
	}
	lengthMS = min(lengthMS, instagramMusicMaxLength.Milliseconds())
	if asset.DurationMS > 0 {
		lengthMS = min(lengthMS, asset.DurationMS-startMS)
	}
	title, artist := asset.Title, asset.Artist
	if title == "" {
		title = asset.OriginalTitle
	}
	if artist == "" && asset.Owner != nil {
		artist = asset.Owner.Username
	}
	return InstagramMusic{
		URL:    asset.URL,
		Title:  title,
		Artist: artist,
		Start:  time.Duration(startMS) * time.Millisecond,
		Length: time.Duration(lengthMS) * time.Millisecond,
	}, true
}

// readInstagramMusic looks for the post's music in the API responses that
// gallery-dl saved in dir (--write-pages, "<n>_<url>.txt").
func readInstagramMusic(dir, shortcode string) (InstagramMusic, bool) {
	pages, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			continue
		}
		if music, ok := ParseInstagramMusic(data, shortcode); ok {
			return music, true
		}
	}
	return InstagramMusic{}, false
}

// downloadInstagramMusic saves the whole track into dir.
func downloadInstagramMusic(music InstagramMusic, dir string) (string, error) {
	response, err := scrapedDownloadClient.Get(music.URL)
	if err != nil {
		return "", fmt.Errorf("download music: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download music: HTTP %d", response.StatusCode)
	}
	trackPath := filepath.Join(dir, "music.m4a")
	if err := saveDownload(response.Body, trackPath); err != nil {
		return "", fmt.Errorf("music: %w", err)
	}
	return trackPath, nil
}

// instagramPhotoWithMusic makes a video in dir that shows the photo while the
// selected part of the music plays, up to instagramPhotoVideoMaxLength.
func instagramPhotoWithMusic(photoPath string, music InstagramMusic, dir string) (string, error) {
	trackPath, err := downloadInstagramMusic(music, dir)
	if err != nil {
		return "", err
	}
	videoPath := filepath.Join(dir, "photo-with-music.mp4")
	if err := helpers.PhotoWithAudio(photoPath, trackPath, videoPath, music.Start, min(music.Length, instagramPhotoVideoMaxLength)); err != nil {
		return "", err
	}
	return videoPath, nil
}

// instagramMusicClip saves the selected part of the music into dir.
func instagramMusicClip(music InstagramMusic, dir string) (*InstagramAudio, error) {
	trackPath, err := downloadInstagramMusic(music, dir)
	if err != nil {
		return nil, err
	}
	clipPath := filepath.Join(dir, "music-clip.m4a")
	if err := helpers.CutAudio(trackPath, clipPath, music.Start, music.Length); err != nil {
		return nil, err
	}
	return &InstagramAudio{Path: clipPath, Title: music.Title, Artist: music.Artist}, nil
}
