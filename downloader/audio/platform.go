package audio

// Platform names, as returned by each Platform's Name method.
const (
	SpotifyName      = "Spotify"
	DeezerName       = "Deezer"
	YouTubeMusicName = "YouTube Music"
	AppleMusicName   = "Apple Music"
)

type Track struct {
	Title          string
	Artist         string
	DurationMs     int
	SourcePlatform string
}

type Platform interface {
	Name() string
	ExtractURL(text string) (string, bool)
	TrackFromURL(trackURL string) (Track, error)
	SearchTrack(track Track) (string, error)
}
