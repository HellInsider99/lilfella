package helpers

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	telegramFileSizeLimit       = 50_000_000
	telegramVideoTargetSize     = 49_000_000
	telegramVideoAudioBitrate   = 96_000
	TelegramVideoMinimumBitrate = 64_000
	telegramVideoEncodeAttempts = 4

	// telegramVideoScaleFilter fits the video in 1920x1920, keeping its aspect
	// ratio and never upscaling, with even sides as yuv420p needs. Together with
	// 8-bit yuv420p and the High profile, it gives H.264 that every Telegram app
	// can decode: 10-bit (High 10) or 4K output plays on iOS but not on macOS.
	telegramVideoScaleFilter = "scale=w='min(1920,iw)':h='min(1920,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2"
)

func FFmpegLocationArgs() []string {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err == nil {
		return []string{"--ffmpeg-location", filepath.Dir(ffmpegPath)}
	}
	homeDir, _ := os.UserHomeDir()
	candidates := []string{"/usr/local/bin", "/opt/homebrew/bin", "/usr/bin"}
	if homeDir != "" {
		candidates = append([]string{filepath.Join(homeDir, "bin")}, candidates...)
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, "ffmpeg")); err == nil {
			return []string{"--ffmpeg-location", candidate}
		}
	}
	return nil
}

func CheckFileSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat downloaded file: %w", err)
	}
	if info.Size() > telegramFileSizeLimit {
		return fmt.Errorf("file too large for Telegram: %.1f MB (limit: 50 MB)", float64(info.Size())/1_000_000)
	}
	return nil
}

func FitVideoToTelegramLimit(path string) (string, func(), error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", func() {}, fmt.Errorf("stat downloaded video: %w", err)
	}
	if info.Size() <= telegramVideoTargetSize {
		return path, func() {}, nil
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", func() {}, fmt.Errorf("video exceeds the safe Telegram upload target and ffmpeg is unavailable: %w", err)
	}
	ffprobePath, err := exec.LookPath("ffprobe")
	if err != nil {
		return "", func() {}, fmt.Errorf("video exceeds the safe Telegram upload target and ffprobe is unavailable: %w", err)
	}

	durationOutput, err := RunToolStdout(ffprobePath, "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path)
	if err != nil {
		return "", func() {}, fmt.Errorf("read video duration with ffprobe: %w", err)
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(durationOutput)), 64)
	if err != nil || duration <= 0 || math.IsInf(duration, 0) || math.IsNaN(duration) {
		return "", func() {}, fmt.Errorf("invalid video duration reported by ffprobe: %q", strings.TrimSpace(string(durationOutput)))
	}
	videoBitrate, err := TelegramVideoBitrate(duration)
	if err != nil {
		return "", func() {}, err
	}

	tempDir, err := os.MkdirTemp(filepath.Dir(path), "telegram-video-")
	if err != nil {
		return "", func() {}, fmt.Errorf("create compressed video temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	compressedPath := filepath.Join(tempDir, "compressed.mp4")

	for attempt := 0; attempt < telegramVideoEncodeAttempts; attempt++ {
		output, err := RunTool(ffmpegPath,
			"-hide_banner", "-loglevel", "error", "-y", "-i", path,
			"-vf", telegramVideoScaleFilter,
			"-c:v", "libx264", "-preset", "veryfast",
			"-pix_fmt", "yuv420p", "-profile:v", "high",
			"-b:v", strconv.Itoa(videoBitrate),
			"-maxrate", strconv.Itoa(videoBitrate),
			"-bufsize", strconv.Itoa(videoBitrate*2),
			"-c:a", "aac", "-b:a", strconv.Itoa(telegramVideoAudioBitrate),
			"-movflags", "+faststart", compressedPath)
		if err != nil {
			cleanup()
			return "", func() {}, fmt.Errorf("compress video for Telegram: %w: %s", err, strings.TrimSpace(string(output)))
		}

		compressedInfo, err := os.Stat(compressedPath)
		if err != nil {
			cleanup()
			return "", func() {}, fmt.Errorf("stat compressed video: %w", err)
		}
		if compressedInfo.Size() <= telegramVideoTargetSize {
			log.Printf("downloader: compressed video for Telegram: original_size_bytes=%d compressed_size_bytes=%d", info.Size(), compressedInfo.Size())
			return compressedPath, cleanup, nil
		}
		videoBitrate = int(float64(videoBitrate) * float64(telegramVideoTargetSize) / float64(compressedInfo.Size()) * 0.95)
		if videoBitrate < TelegramVideoMinimumBitrate {
			break
		}
	}

	cleanup()
	return "", func() {}, fmt.Errorf("compressed video still exceeds the safe Telegram upload target after %d attempts", telegramVideoEncodeAttempts)
}

func VideoThumbnail(path string) (string, func(), error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", func() {}, fmt.Errorf("find ffmpeg for video thumbnail: %w", err)
	}

	tempDir, err := os.MkdirTemp("", "lilfella-video-thumb-")
	if err != nil {
		return "", func() {}, fmt.Errorf("create video thumbnail temp directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	thumbnailPath := filepath.Join(tempDir, "thumbnail.jpg")

	for _, quality := range []string{"5", "10", "15"} {
		output, err := RunTool(ffmpegPath,
			"-hide_banner", "-loglevel", "error", "-y",
			"-ss", "0.2", "-i", path,
			"-frames:v", "1",
			"-vf", "scale=320:320:force_original_aspect_ratio=decrease",
			"-q:v", quality, "-update", "1", thumbnailPath)
		if err != nil {
			cleanup()
			return "", func() {}, fmt.Errorf("generate video thumbnail: %w: %s", err, strings.TrimSpace(string(output)))
		}

		info, err := os.Stat(thumbnailPath)
		if err != nil {
			cleanup()
			return "", func() {}, fmt.Errorf("stat generated video thumbnail: %w", err)
		}
		if info.Size() <= 200_000 {
			return thumbnailPath, cleanup, nil
		}
	}

	cleanup()
	return "", func() {}, fmt.Errorf("generated video thumbnail exceeds Telegram's 200 KB limit")
}

func TelegramVideoBitrate(duration float64) (int, error) {
	totalBitrate := float64(telegramVideoTargetSize) * 8 / duration
	videoBitrate := int((totalBitrate - telegramVideoAudioBitrate) * 0.97)
	if videoBitrate < TelegramVideoMinimumBitrate {
		return 0, fmt.Errorf("video is too long to fit under Telegram's 50 MB limit at the minimum video bitrate")
	}
	return videoBitrate, nil
}

// PhotoWithAudio writes an .mp4 to dest that shows the photo for length while
// the audio plays from start. It ends early if the audio does.
func PhotoWithAudio(photoPath, audioPath, dest string, start, length time.Duration) error {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("find ffmpeg for photo with audio: %w", err)
	}
	output, err := RunTool(ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-loop", "1", "-framerate", "25", "-t", ffmpegSeconds(length), "-i", photoPath,
		"-ss", ffmpegSeconds(start), "-t", ffmpegSeconds(length), "-i", audioPath,
		"-map", "0:v:0", "-map", "1:a:0",
		// JPEGs use the full color range; videos need the limited one.
		"-vf", telegramVideoScaleFilter+":out_range=tv,format=yuv420p,setsar=1",
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage", "-crf", "20",
		"-pix_fmt", "yuv420p", "-profile:v", "high",
		"-c:a", "aac", "-b:a", "128k",
		"-shortest", "-movflags", "+faststart", dest)
	if err != nil {
		return fmt.Errorf("make video from photo and audio: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// CutAudio writes the part of the audio at source that begins at start and
// lasts length to dest, an .m4a file. It ends early if the audio does.
func CutAudio(source, dest string, start, length time.Duration) error {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("find ffmpeg to cut audio: %w", err)
	}
	output, err := RunTool(ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", ffmpegSeconds(start), "-t", ffmpegSeconds(length), "-i", source,
		"-map", "0:a:0", "-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart", dest)
	if err != nil {
		return fmt.Errorf("cut audio: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func ffmpegSeconds(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', 3, 64)
}

// VideoInfo is what Telegram needs to lay out a video before it plays it: the
// size as displayed (after rotation and pixel aspect ratio) and the duration
// in whole seconds. Zero means unknown.
type VideoInfo struct {
	Width    int
	Height   int
	Duration int
}

// ProbeVideo reads a video's display size and duration with ffprobe. Telegram's
// iOS and macOS apps size the player from the width and height sent with the
// video, so without them a vertical video can be squeezed into a square.
func ProbeVideo(path string) (VideoInfo, error) {
	ffprobePath, err := exec.LookPath("ffprobe")
	if err != nil {
		return VideoInfo{}, fmt.Errorf("find ffprobe for video info: %w", err)
	}
	output, err := RunToolStdout(ffprobePath,
		"-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,sample_aspect_ratio:stream_tags=rotate:stream_side_data=rotation:format=duration",
		"-of", "json", path)
	if err != nil {
		return VideoInfo{}, fmt.Errorf("read video info with ffprobe: %w", err)
	}
	return ParseVideoProbe(output)
}

// ParseVideoProbe turns ffprobe's JSON output (as ProbeVideo requests it) into
// a VideoInfo. A rotation of 90 or 270 degrees swaps width and height, and a
// non-square pixel aspect ratio stretches the width, as players do.
func ParseVideoProbe(data []byte) (VideoInfo, error) {
	var probe struct {
		Streams []struct {
			Width             int    `json:"width"`
			Height            int    `json:"height"`
			SampleAspectRatio string `json:"sample_aspect_ratio"`
			Tags              struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			SideDataList []struct {
				Rotation *float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return VideoInfo{}, fmt.Errorf("parse ffprobe output: %w", err)
	}
	if len(probe.Streams) == 0 {
		return VideoInfo{}, fmt.Errorf("ffprobe found no video stream")
	}
	stream := probe.Streams[0]
	if stream.Width <= 0 || stream.Height <= 0 {
		return VideoInfo{}, fmt.Errorf("ffprobe reported invalid video size %dx%d", stream.Width, stream.Height)
	}

	width, height := stream.Width, stream.Height
	if num, den, ok := parseRatio(stream.SampleAspectRatio); ok && num != den {
		width = int(math.Round(float64(width) * float64(num) / float64(den)))
	}

	rotation := 0.0
	for _, sideData := range stream.SideDataList {
		if sideData.Rotation != nil {
			rotation = *sideData.Rotation
			break
		}
	}
	if rotation == 0 && stream.Tags.Rotate != "" {
		rotation, _ = strconv.ParseFloat(stream.Tags.Rotate, 64)
	}
	if quarterTurns := int(math.Round(rotation/90)) % 2; quarterTurns != 0 {
		width, height = height, width
	}

	info := VideoInfo{Width: width, Height: height}
	if duration, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil && duration > 0 && !math.IsInf(duration, 0) {
		info.Duration = max(1, int(math.Round(duration)))
	}
	return info, nil
}

// parseRatio parses "num:den" with both parts positive.
func parseRatio(ratio string) (int, int, bool) {
	numText, denText, found := strings.Cut(ratio, ":")
	if !found {
		return 0, 0, false
	}
	num, numErr := strconv.Atoi(numText)
	den, denErr := strconv.Atoi(denText)
	if numErr != nil || denErr != nil || num <= 0 || den <= 0 {
		return 0, 0, false
	}
	return num, den, true
}

// squareCoverCrop cuts the largest centred square from a picture's 16:9 area.
// YouTube's 4:3 thumbnails (hqdefault) letterbox a 16:9 frame, and a YouTube
// Music track's frame has the square album art in its middle, so this keeps
// the album art and drops the bars.
const squareCoverCrop = "crop=w='min(min(iw,ih),iw*9/16)':h='min(min(iw,ih),iw*9/16)'"

// SquareCover writes a square JPEG cover cut from source, at most maxSide
// pixels wide (never upscaled). If maxBytes is above zero, it lowers the JPEG
// quality until the file fits, and fails if it never does.
func SquareCover(source, dest string, maxSide int, maxBytes int64) error {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("find ffmpeg for cover: %w", err)
	}
	filter := fmt.Sprintf("%s,scale=w='min(%d,iw)':h='min(%d,ih)'", squareCoverCrop, maxSide, maxSide)
	for _, quality := range []string{"2", "5", "10", "15"} {
		output, err := RunTool(ffmpegPath,
			"-hide_banner", "-loglevel", "error", "-y", "-i", source,
			"-frames:v", "1", "-vf", filter,
			"-q:v", quality, "-update", "1", dest)
		if err != nil {
			return fmt.Errorf("make square cover: %w: %s", err, strings.TrimSpace(string(output)))
		}
		info, err := os.Stat(dest)
		if err != nil {
			return fmt.Errorf("stat square cover: %w", err)
		}
		if maxBytes <= 0 || info.Size() <= maxBytes {
			return nil
		}
	}
	return fmt.Errorf("square cover exceeds %d bytes", maxBytes)
}

// EmbedAudioCover writes artist and title tags, and coverPath (if not empty)
// as the front cover, into the mp3 at audioPath, replacing the file. Music
// players, and Telegram apps that read the file's own tags, then show them.
func EmbedAudioCover(audioPath, coverPath, artist, title string) error {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("find ffmpeg for audio tags: %w", err)
	}
	taggedPath := strings.TrimSuffix(audioPath, filepath.Ext(audioPath)) + ".tagged.mp3"

	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", audioPath}
	if coverPath != "" {
		args = append(args, "-i", coverPath, "-map", "0:a", "-map", "1:v",
			"-metadata:s:v", "title=Album cover", "-metadata:s:v", "comment=Cover (front)",
			"-disposition:v", "attached_pic")
	} else {
		args = append(args, "-map", "0:a")
	}
	args = append(args, "-c", "copy", "-id3v2_version", "3")
	if artist != "" {
		args = append(args, "-metadata", "artist="+artist)
	}
	if title != "" {
		args = append(args, "-metadata", "title="+title)
	}
	args = append(args, taggedPath)

	if output, err := RunTool(ffmpegPath, args...); err != nil {
		_ = os.Remove(taggedPath)
		return fmt.Errorf("embed audio cover and tags: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if err := os.Rename(taggedPath, audioPath); err != nil {
		_ = os.Remove(taggedPath)
		return fmt.Errorf("replace audio with tagged copy: %w", err)
	}
	return nil
}
