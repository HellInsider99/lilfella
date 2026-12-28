package audio

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"

	"lilfella/helpers"
)

// youtubeAlternativeTries is how many other uploads to try to download.
const youtubeAlternativeTries = 3

// youtubeUnavailablePattern finds yt-dlp's errors for a video YouTube won't
// play here, such as one its label didn't release in the server's country.
var youtubeUnavailablePattern = regexp.MustCompile(`(?i)video unavailable|video is (?:not available|unavailable)|not made this video available in your country`)

// YouTubeSearchEntry is one search result, as yt-dlp prints it.
type YouTubeSearchEntry struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Duration float64 `json:"duration"`
}

// YouTubeAudioOrAlternative is YouTubeAudio, but if YouTube says the video is
// not available, it downloads another upload of the same recording: labels
// often release one track several times, each for different countries.
func YouTubeAudioOrAlternative(rawURL string, track Track) (string, func(), error) {
	path, cleanup, err := YouTubeAudio(rawURL)
	if err == nil || !IsYouTubeUnavailable(err) {
		return path, cleanup, err
	}

	log.Printf("downloader: YouTube video unavailable here; looking for another upload: artist=%q title=%q", track.Artist, track.Title)
	entries, searchErr := searchYouTubeUploads(track)
	if searchErr != nil {
		return "", func() {}, fmt.Errorf("%w; search for another upload: %v", err, searchErr)
	}
	videoID, _ := ExtractYouTubeVideoID(rawURL)
	alternatives := SelectYouTubeAlternatives(track, videoID, entries)
	for index, alternative := range alternatives {
		if index == youtubeAlternativeTries {
			break
		}
		path, cleanup, alternativeErr := YouTubeAudio(alternative.URL)
		if alternativeErr == nil {
			log.Printf("downloader: using another YouTube upload: url=%q title=%q artist=%q", alternative.URL, alternative.Title, alternative.Artist)
			return path, cleanup, nil
		}
	}
	return "", func() {}, fmt.Errorf("%w; no other upload could be downloaded (%d found)", err, len(alternatives))
}

// IsYouTubeUnavailable reports whether a download failed because YouTube won't
// play the video here.
func IsYouTubeUnavailable(err error) bool {
	return err != nil && youtubeUnavailablePattern.MatchString(err.Error())
}

// searchYouTubeUploads searches YouTube with yt-dlp, which needs no API quota.
// "topic" brings up the "Artist - Topic" channels, where labels' releases are.
func searchYouTubeUploads(track Track) ([]YouTubeSearchEntry, error) {
	name, _ := SplitTitleVersion(CleanTrackTitle(track.Title))
	term := strings.Join(strings.Fields(CleanArtistName(track.Artist)+" "+name+" topic"), " ")
	output, err := helpers.RunToolStdout("yt-dlp", "--flat-playlist",
		"--print", "%(.{id,title,channel,duration})j", "ytsearch30:"+term)
	if err != nil {
		return nil, fmt.Errorf("run yt-dlp search: %w", err)
	}
	var entries []YouTubeSearchEntry
	for _, line := range strings.Split(string(output), "\n") {
		var entry YouTubeSearchEntry
		if json.Unmarshal([]byte(line), &entry) == nil && entry.ID != "" {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// SelectYouTubeAlternatives returns the search entries that are the same
// recording as track, in search order, without the video excludeID.
func SelectYouTubeAlternatives(track Track, excludeID string, entries []YouTubeSearchEntry) []TrackResult {
	var alternatives []TrackResult
	for _, entry := range entries {
		if entry.ID == excludeID {
			continue
		}
		title, artist := YouTubeVideoTrackName(entry.Title, entry.Channel)
		result := TrackResult{
			Title:      title,
			Artist:     artist,
			DurationMs: int(entry.Duration * 1000),
			URL:        "https://music.youtube.com/watch?v=" + entry.ID,
		}
		if FindVersionMatch(track.DurationMs, CleanTrackTitle(track.Title), CleanArtistName(track.Artist), []TrackResult{result}) != nil {
			alternatives = append(alternatives, result)
		}
	}
	return alternatives
}
