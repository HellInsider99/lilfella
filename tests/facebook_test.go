package tests

import (
	"testing"

	"lilfella/downloader/visual"
)

func TestIsFacebookPostURL(t *testing.T) {
	for _, rawURL := range []string{
		"https://www.facebook.com/share/p/19RfrHAvRJ/",
		"https://www.facebook.com/share/r/1FWuxMpCu9/",
		"https://www.facebook.com/share/v/1AbCdEf/",
		"https://www.facebook.com/share/1MXJReXCCd/",
		"https://www.facebook.com/reel/2696050807513524",
		"https://m.facebook.com/reel/2696050807513524/",
		"https://facebook.com/NASA/posts/pfbid029kdEoy",
		"https://www.facebook.com/100000330600760/posts/30590022190592067/?rdid=x",
		"https://www.facebook.com/NASA/videos/whats-up/1196498732708107/",
		"https://www.facebook.com/watch/?v=1196498732708107",
		"https://www.facebook.com/story.php?story_fbid=1&id=2",
		"https://www.facebook.com/permalink.php?story_fbid=1&id=2",
		"https://www.facebook.com/photo/?fbid=1726643318831037&set=a.4",
		"https://www.facebook.com/photo.php?fbid=1",
		"https://www.facebook.com/NASA/photos/a.1/2/",
		"https://www.facebook.com/groups/123/posts/456/",
		"https://fb.watch/abc_DEF1/",
	} {
		if !visual.IsFacebookPostURL(rawURL) {
			t.Errorf("IsFacebookPostURL(%q) = false, want true", rawURL)
		}
	}
	for _, rawURL := range []string{
		"https://www.facebook.com/NASA",
		"https://www.facebook.com/NASA/",
		"https://www.facebook.com/login/",
		"https://www.facebook.com/groups/123",
		"https://facebook.com.evil.com/share/p/19RfrHAvRJ/",
		"https://user@www.facebook.com/share/p/19RfrHAvRJ/",
		"https://www.facebook.com:8443/reel/1",
		"https://fb.watch/a/b",
		"ftp://www.facebook.com/reel/1",
	} {
		if visual.IsFacebookPostURL(rawURL) {
			t.Errorf("IsFacebookPostURL(%q) = true, want false", rawURL)
		}
	}
}

func TestFindDownloadableMediaFacebook(t *testing.T) {
	tests := []struct{ text, wantURL string }{
		{"look https://www.facebook.com/share/p/19RfrHAvRJ/", "https://www.facebook.com/share/p/19RfrHAvRJ/"},
		{"(https://www.facebook.com/reel/2696050807513524).", "https://www.facebook.com/reel/2696050807513524"},
		{"page https://www.facebook.com/NASA and post https://fb.watch/abc_DEF1/", "https://fb.watch/abc_DEF1/"},
	}
	for _, test := range tests {
		gotURL, gotType, ok := visual.FindDownloadableMedia(test.text)
		if gotURL != test.wantURL || gotType != visual.LinkFacebook || !ok {
			t.Errorf("FindDownloadableMedia(%q) = %q, %q, %t; want %q, %q, true", test.text, gotURL, gotType, ok, test.wantURL, visual.LinkFacebook)
		}
	}
	if _, _, ok := visual.FindDownloadableMedia("https://www.facebook.com/NASA"); ok {
		t.Error("a Facebook page link was taken for a post")
	}
}
