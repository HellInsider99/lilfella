package tests

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilfella/downloader/visual"
	"lilfella/helpers"
)

func TestParseInstagramMusic(t *testing.T) {
	const link = `"progressive_download_url":"https://scontent.cdninstagram.com/a.m4a"`
	tests := []struct {
		name          string
		media         string
		start, length time.Duration
		found         bool
	}{
		{"selected part, not the highlight", `"music_metadata":{"music_info":{"music_asset_info":{` + link + `,"duration_in_ms":180000,"highlight_start_times_in_ms":[5000]},"music_consumption_info":{"audio_asset_start_time_in_ms":42500,"overlap_duration_in_ms":15000}}}`, 42500 * time.Millisecond, 15 * time.Second, true},
		{"selected from the very start", `"music_metadata":{"music_info":{"music_asset_info":{` + link + `,"highlight_start_times_in_ms":[5000]},"music_consumption_info":{"audio_asset_start_time_in_ms":0,"overlap_duration_in_ms":15000}}}`, 0, 15 * time.Second, true},
		{"reel music", `"music_metadata":null,"clips_metadata":{"music_info":{"music_asset_info":{` + link + `},"music_consumption_info":{"audio_asset_start_time_in_ms":1000,"overlap_duration_in_ms":9000}}}`, time.Second, 9 * time.Second, true},
		{"original sound", `"clips_metadata":{"music_info":null,"original_sound_info":{` + link + `,"duration_in_ms":7000}}`, 0, 7 * time.Second, true},
		{"no selection", `"music_metadata":{"music_info":{"music_asset_info":{` + link + `,"highlight_start_times_in_ms":[5000]}}}`, 5 * time.Second, 30 * time.Second, true},
		{"cut at the end of the track", `"music_metadata":{"music_info":{"music_asset_info":{` + link + `,"duration_in_ms":50000},"music_consumption_info":{"audio_asset_start_time_in_ms":40000,"overlap_duration_in_ms":30000}}}`, 40 * time.Second, 10 * time.Second, true},
		{"muted", `"music_metadata":{"music_info":{"music_asset_info":{` + link + `},"music_consumption_info":{"should_mute_audio":true}}}`, 0, 0, false},
		{"foreign host", `"music_metadata":{"music_info":{"music_asset_info":{"progressive_download_url":"https://evil.com/a.m4a"}}}`, 0, 0, false},
		{"no music", `"music_metadata":null`, 0, 0, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item := `{"items":[{"code":"OTHER"},{"code":"ABC",` + test.media + `}]}`
			for _, body := range []string{item, `{"data":{"xdt_api__v1__media__shortcode__web_info":` + item + `}}`} {
				got, ok := visual.ParseInstagramMusic([]byte(body), "ABC")
				if ok != test.found || got.Start != test.start || got.Length != test.length {
					t.Errorf("ParseInstagramMusic() = %+v, %t; want start %s, length %s, %t", got, ok, test.start, test.length, test.found)
				}
			}
		})
	}
	if _, ok := visual.ParseInstagramMusic([]byte("<html>"), "ABC"); ok {
		t.Error("music found in a page that is not JSON")
	}
}

func TestPhotoWithAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	photo, audio, video := filepath.Join(dir, "p.jpg"), filepath.Join(dir, "a.m4a"), filepath.Join(dir, "v.mp4")
	// The audio is silent for 4 seconds, then a tone.
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "testsrc=size=1081x1351", "-frames:v", "1", photo},
		{"-f", "lavfi", "-i", "sine=duration=10", "-af", "volume=0:enable='lt(t,4)'", audio},
	} {
		if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
			t.Fatalf("make test input: %v: %s", err, output)
		}
	}
	if err := helpers.PhotoWithAudio(photo, audio, video, 5*time.Second, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	// Any silence would mean the wrong part of the audio was used.
	output, err := exec.Command(ffmpeg, "-i", video, "-af", "silencedetect=d=0.5", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("read video: %v: %s", err, output)
	}
	if strings.Contains(string(output), "silence_start") {
		t.Errorf("video plays the silent part of the audio")
	}
	for _, want := range []string{"Duration: 00:00:03.0", "yuv420p(tv", "1080x1350"} {
		if !strings.Contains(string(output), want) {
			t.Errorf("video info lacks %q: %s", want, output)
		}
	}
}

func TestParseInstagramMusicNames(t *testing.T) {
	const link = `"progressive_download_url":"https://scontent.cdninstagram.com/a.m4a"`
	for body, want := range map[string][2]string{
		`{"code":"ABC","music_metadata":{"music_info":{"music_asset_info":{` + link + `,"title":"Song","display_artist":"Band"}}}}`:                         {"Song", "Band"},
		`{"code":"ABC","clips_metadata":{"original_sound_info":{` + link + `,"original_audio_title":"Original audio","ig_artist":{"username":"someone"}}}}`: {"Original audio", "someone"},
	} {
		got, ok := visual.ParseInstagramMusic([]byte(body), "ABC")
		if !ok || got.Title != want[0] || got.Artist != want[1] {
			t.Errorf("ParseInstagramMusic(%s) = %+v, %t; want names %q", body, got, ok, want)
		}
	}
}

func TestCutAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	source, clip := filepath.Join(dir, "a.m4a"), filepath.Join(dir, "clip.m4a")
	// Silent for 4 seconds, then a tone: silence in the clip means a wrong cut.
	if output, err := exec.Command(ffmpeg, "-f", "lavfi", "-i", "sine=duration=10", "-af", "volume=0:enable='lt(t,4)'", source).CombinedOutput(); err != nil {
		t.Fatalf("make test input: %v: %s", err, output)
	}
	if err := helpers.CutAudio(source, clip, 5*time.Second, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(ffmpeg, "-i", clip, "-af", "silencedetect=d=0.5", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("read clip: %v: %s", err, output)
	}
	if strings.Contains(string(output), "silence_start") || !strings.Contains(string(output), "Duration: 00:00:03.0") {
		t.Errorf("clip is not the 3-second tone: %s", output)
	}
}
