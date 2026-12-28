package audio

import (
	"fmt"
	"regexp"
	"strings"
)

// versionMatchToleranceMs is how far apart the lengths may be when the titles
// differ by a version label. It is tighter than durationToleranceMs because
// the length is then the main sign that both are the same recording.
const versionMatchToleranceMs = 5_000

var (
	titleGroupPattern  = regexp.MustCompile(`\s*(?:\([^)]*\)|\[[^\]]*\])`)
	titleSuffixPattern = regexp.MustCompile(`\s+[-–—]\s+.*$`)
	originalMixPattern = regexp.MustCompile(`\boriginal mix\b`)
	// otherRecordingPattern finds labels that mean a different recording, even
	// at the same length. Go's \b only knows Latin letters, so the Cyrillic
	// words are matched anywhere.
	otherRecordingPattern = regexp.MustCompile(`\b(?:remix|mix|live|acoustic|unplugged|instrumental|karaoke|cover|demo|sped|slowed|nightcore|reverb|8d|a ?cappella|acapella|piano|orchestral|session|part|pt|hours?)\b|ремікс|ремикс|наживо|кавер|караоке|акусти|інструментал|инструментал`)
)

// SplitTitleVersion splits a cleaned title into the song's name and its version
// label: the parts in brackets and after " - ". "song (kurayamino variation)"
// gives "song" and "(kurayamino variation)".
func SplitTitleVersion(cleanTitle string) (string, string) {
	var labels []string
	keep := func(label string) string {
		labels = append(labels, strings.TrimSpace(label))
		return " "
	}
	name := titleGroupPattern.ReplaceAllStringFunc(cleanTitle, keep)
	name = titleSuffixPattern.ReplaceAllStringFunc(name, keep)
	return strings.Join(strings.Fields(name), " "), strings.Join(labels, " ")
}

// FindVersionMatch finds the same recording listed with a version label on one
// platform and without it on the other, such as "Clubbed to Death" and "Clubbed
// to Death (Kurayamino Variation)". The song name, the artist and the length
// must all agree, and the label must not name another recording, like a remix.
func FindVersionMatch(originalDurationMs int, originalCleanTitle, originalCleanArtist string, results []TrackResult) *TrackResult {
	originalName, originalLabel := SplitTitleVersion(originalCleanTitle)
	if originalName == "" || originalDurationMs <= 0 {
		return nil
	}
	originalArtists := CleanCollaboratingArtists(originalCleanArtist)
	for index := range results {
		result := &results[index]
		if result.URL == "" || result.DurationMs <= 0 {
			continue
		}
		difference := originalDurationMs - result.DurationMs
		if max(difference, -difference) > versionMatchToleranceMs {
			continue
		}
		name, label := SplitTitleVersion(CleanTrackTitle(result.Title))
		// Two different labels are two versions, so one side must have none.
		if (originalLabel != "") == (label != "") {
			continue
		}
		if otherRecordingPattern.MatchString(originalMixPattern.ReplaceAllString(originalLabel+label, "")) {
			continue
		}
		if CalculateSimilarity(originalName, name) < 90.0 || !anyArtistMatches(originalArtists, CleanCollaboratingArtists(result.Artist)) {
			continue
		}
		fmt.Printf("Match Check -> version match: '%s' vs '%s' (difference: %dms)\n", originalCleanTitle, result.Title, difference)
		return result
	}
	return nil
}

func anyArtistMatches(left, right []string) bool {
	for _, a := range left {
		for _, b := range right {
			if CalculateSimilarity(a, b) >= 90.0 {
				return true
			}
		}
	}
	return false
}
