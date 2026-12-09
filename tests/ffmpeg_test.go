package tests

import (
	"os"
	"path/filepath"
	"testing"

	"lilfella/helpers"
)

func TestFitVideoToTelegramLimitLeavesSmallFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.mp4")
	if err := os.WriteFile(path, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}

	got, cleanup, err := helpers.FitVideoToTelegramLimit(path)
	if err != nil {
		t.Fatalf("FitVideoToTelegramLimit() error = %v", err)
	}
	defer cleanup()
	if got != path {
		t.Errorf("FitVideoToTelegramLimit() path = %q, want %q", got, path)
	}
}

func TestTelegramVideoBitrate(t *testing.T) {
	bitrate, err := helpers.TelegramVideoBitrate(60)
	if err != nil {
		t.Fatalf("TelegramVideoBitrate(60) error = %v", err)
	}
	if bitrate < helpers.TelegramVideoMinimumBitrate {
		t.Errorf("TelegramVideoBitrate(60) = %d, want at least %d", bitrate, helpers.TelegramVideoMinimumBitrate)
	}

	if _, err := helpers.TelegramVideoBitrate(7_000); err == nil {
		t.Fatal("TelegramVideoBitrate(7000) error = nil, want too-long-video error")
	}
}

func TestParseVideoProbe(t *testing.T) {
	tests := []struct {
		name string
		json string
		want helpers.VideoInfo
	}{
		{
			name: "vertical",
			json: `{"streams":[{"width":1080,"height":1920,"sample_aspect_ratio":"1:1"}],"format":{"duration":"14.6"}}`,
			want: helpers.VideoInfo{Width: 1080, Height: 1920, Duration: 15},
		},
		{
			name: "rotated by display matrix",
			json: `{"streams":[{"width":1920,"height":1080,"side_data_list":[{"side_data_type":"Display Matrix","rotation":-90}]}],"format":{"duration":"3.0"}}`,
			want: helpers.VideoInfo{Width: 1080, Height: 1920, Duration: 3},
		},
		{
			name: "rotated by tag",
			json: `{"streams":[{"width":1920,"height":1080,"tags":{"rotate":"270"}}],"format":{"duration":"3.0"}}`,
			want: helpers.VideoInfo{Width: 1080, Height: 1920, Duration: 3},
		},
		{
			name: "upside down keeps size",
			json: `{"streams":[{"width":720,"height":1280,"side_data_list":[{"rotation":180}]}],"format":{"duration":"3.0"}}`,
			want: helpers.VideoInfo{Width: 720, Height: 1280, Duration: 3},
		},
		{
			name: "non-square pixels",
			json: `{"streams":[{"width":720,"height":1280,"sample_aspect_ratio":"4:3"}],"format":{}}`,
			want: helpers.VideoInfo{Width: 960, Height: 1280},
		},
		{
			name: "unknown pixel ratio and short clip",
			json: `{"streams":[{"width":720,"height":1280,"sample_aspect_ratio":"0:1"}],"format":{"duration":"0.3"}}`,
			want: helpers.VideoInfo{Width: 720, Height: 1280, Duration: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := helpers.ParseVideoProbe([]byte(tt.json))
			if err != nil {
				t.Fatalf("ParseVideoProbe() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("ParseVideoProbe() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseVideoProbeRejectsMissingVideo(t *testing.T) {
	for _, data := range []string{`{"streams":[],"format":{}}`, `{"streams":[{"width":0,"height":0}]}`, `not json`} {
		if _, err := helpers.ParseVideoProbe([]byte(data)); err == nil {
			t.Errorf("ParseVideoProbe(%q) error = nil, want error", data)
		}
	}
}
