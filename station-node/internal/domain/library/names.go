package library

import (
	"crypto/md5" //nolint:gosec // G501: MD5 is a change fingerprint here, not a security hash
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DirectoriesHashRecord returns a hash of the directories' total file size and latest modification time.
func DirectoriesHashRecord(directories []string) (string, error) {
	var (
		totalSize    int64
		lastModified time.Time
	)

	sort.Strings(directories)

	skipExts := map[string]struct{}{".ppbd": {}, ".ini": {}}

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	errCh := make(chan error, len(directories))

	for _, path := range directories {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()

			err := filepath.Walk(path, func(filePath string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}

				if info.IsDir() {
					return nil
				}

				if _, skip := skipExts[filepath.Ext(filePath)]; skip {
					return nil
				}

				mu.Lock()

				totalSize += info.Size()
				if info.ModTime().After(lastModified) {
					lastModified = info.ModTime()
				}
				mu.Unlock()

				return nil
			})
			if err != nil {
				errCh <- err
			}
		}(path)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			return "", err
		}
	}

	data := fmt.Sprintf("%d-%d", totalSize, lastModified.UnixNano())
	//nolint:gosec // G401: MD5 is a change fingerprint here, not a security hash
	hash := md5.Sum([]byte(data))

	return hex.EncodeToString(hash[:]), nil
}

var (
	camelCaseRegex      = regexp.MustCompile("([a-z])([A-Z])")
	trailingDigitsRegex = regexp.MustCompile(`([a-zA-Z])\d{2,}\b`)
	bracketsRegex       = regexp.MustCompile(`[\[\(][^\]\)]*[\]\)]`)
	specialCharsRegex   = regexp.MustCompile(`[^\p{L}\p{N}\s'":-]`)
	extraSpacesRegex    = regexp.MustCompile(`\s+`)
	wordsToRemoveRegex  = regexp.MustCompile(`(?i)\b(dlc|crack|patch|update|fix|repack|multi|rus|eng|engrus|multie|pack)\b`)
)

// NamePrettifier normalizes a game name for matching.
func NamePrettifier(name string) string {
	name = camelCaseRegex.ReplaceAllString(name, "$1 $2")
	name = trailingDigitsRegex.ReplaceAllString(name, "$1")
	name = bracketsRegex.ReplaceAllString(name, "")
	name = specialCharsRegex.ReplaceAllString(name, "")
	name = strings.ToLower(name)
	name = wordsToRemoveRegex.ReplaceAllString(name, "")
	name = extraSpacesRegex.ReplaceAllString(name, " ")

	return strings.TrimSpace(name)
}

// LevenshteinDistanceInPercent returns the similarity of s1 and s2, in percent, from their Levenshtein distance.
func LevenshteinDistanceInPercent(s1, s2 string) int {
	lenS1, lenS2 := len(s1), len(s2)
	if lenS1 == 0 || lenS2 == 0 {
		return 0
	}

	prevRow := make([]int, lenS2+1)
	currRow := make([]int, lenS2+1)

	for j := range prevRow {
		prevRow[j] = j
	}

	for i := 1; i <= lenS1; i++ {
		currRow[0] = i

		for j := 1; j <= lenS2; j++ {
			cost := 0
			if s1[i-1] != s2[j-1] {
				cost = 1
			}

			currRow[j] = min(currRow[j-1]+1, prevRow[j]+1, prevRow[j-1]+cost)
		}

		copy(prevRow, currRow)
	}

	maxLen := max(lenS1, lenS2)

	return 100 - (currRow[lenS2] * 100 / maxLen)
}

var platformMap = map[string]string{
	".exe":    "Windows",
	".nsp":    "Switch",
	".x86_64": "Linux",
}

// PlatformByExtantion returns the platform of the executable extension, or "unknown".
func PlatformByExtantion(extantion string) string {
	if platform, found := platformMap[extantion]; found {
		return platform
	}

	return "unknown"
}
