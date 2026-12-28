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
	// sameRecordingPattern finds labels that say nothing about the version: the
	// film a song is from, a remaster, "original mix".
	sameRecordingPattern = regexp.MustCompile(`[(\[]\s*from\s[^)\]]*[)\]]|(?:^|[-–—]\s*)from\s.*$|\boriginal mix\b|\b(?:\d{4}\s+)?remaster(?:ed)?(?:\s+\d{4})?\b`)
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
// The artist may be abbreviated: "Robert D" is "Rob Dougan".
func FindVersionMatch(originalDurationMs int, originalCleanTitle, originalCleanArtist string, results []TrackResult) *TrackResult {
	originalName, originalLabel := SplitTitleVersion(originalCleanTitle)
	if originalName == "" || originalDurationMs <= 0 {
		return nil
	}
	originalLabel = versionLabel(originalLabel)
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
		label = versionLabel(label)
		// Two different labels are two versions, so one side must have none.
		if label != originalLabel && (originalLabel != "" && label != "" || otherRecordingPattern.MatchString(originalLabel+label)) {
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

// versionLabel drops the parts of a label that don't name a version.
func versionLabel(label string) string {
	label = sameRecordingPattern.ReplaceAllString(label, " ")
	return strings.Join(strings.FieldsFunc(label, func(r rune) bool {
		return strings.ContainsRune(" ()[]-–—", r)
	}), " ")
}

func anyArtistMatches(left, right []string) bool {
	for _, a := range left {
		for _, b := range right {
			if CalculateSimilarity(a, b) >= 90.0 || artistAbbreviates(a, b) {
				return true
			}
		}
	}
	return false
}

// artistAbbreviates reports whether two names of at least two words are the
// same but for shortened words, such as "rob d." and "robert dougan".
func artistAbbreviates(a, b string) bool {
	left, right := strings.Fields(a), strings.Fields(b)
	if len(left) < 2 || len(left) != len(right) {
		return false
	}
	for index := range left {
		x, y := strings.TrimSuffix(left[index], "."), strings.TrimSuffix(right[index], ".")
		if x == "" || y == "" || !strings.HasPrefix(x, y) && !strings.HasPrefix(y, x) {
			return false
		}
	}
	return true
}
