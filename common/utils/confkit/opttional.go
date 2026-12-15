package confkit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"

	"gopkg.in/yaml.v3"
)

// LoadOptionalYAMLs loads optional YAML files from directories.
func LoadOptionalYAMLs[T any](dirs []string) ([]T, error) {
	var results []T

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !isYAML(entry.Name()) {
				continue
			}

			data, err := os.ReadFile(filepath.Join(dir, entry.Name())) //nolint:gosec // G304: the directory is an internal parameter, not user input
			if err != nil {
				continue
			}

			var cfg T
			if err := yaml.Unmarshal(data, &cfg); err != nil {
				continue
			}

			results = append(results, cfg)
		}
	}

	return results, nil
}

// LoadOptionalJSONs loads optional JSON files from directories.
func LoadOptionalJSONs[T any](dirs []string) ([]T, error) {
	var results []T

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !isJSON(entry.Name()) {
				continue
			}

			filePath := filepath.Join(dir, entry.Name())

			data, err := os.ReadFile(filePath) //nolint:gosec // G304: the directory is an internal parameter, not user input
			if err != nil {
				continue
			}

			// Remove JSONC comments before parsing
			data = stripJSONComments(data)

			var cfg T
			if err := json.Unmarshal(data, &cfg); err != nil {
				continue
			}

			if reflect.DeepEqual(cfg, reflect.Zero(reflect.TypeOf(cfg)).Interface()) {
				continue
			}

			results = append(results, cfg)
		}
	}

	return results, nil
}

// LoadOptionalJSON loads a single optional JSON file.
// Returns the parsed config and a boolean indicating if the file was loaded successfully.
func LoadOptionalJSON[T any](filePath string) (T, bool) {
	var cfg T

	data, err := os.ReadFile(filePath) //nolint:gosec // G304: the file path is an internal parameter, not user input
	if err != nil {
		return cfg, false
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, false
	}

	return cfg, true
}

func isYAML(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".yaml" || ext == ".yml"
}

func isJSON(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".json" || ext == ".jsonc"
}

// stripJSONComments removes // and /* */ style comments from JSON data.
// This allows parsing of JSONC (JSON with Comments) files.
//
//nolint:gocyclo,nestif // a character-by-character state machine; splitting it would obscure the comment-stripping logic
func stripJSONComments(data []byte) []byte {
	var result bytes.Buffer

	inString := false
	inSingleComment := false
	inMultiComment := false
	escapeNext := false

	for i := 0; i < len(data); i++ {
		ch := data[i]

		// Handle escape sequences in strings
		if escapeNext {
			result.WriteByte(ch)

			escapeNext = false

			continue
		}

		// Check for escape character in strings
		if inString && ch == '\\' {
			result.WriteByte(ch)

			escapeNext = true

			continue
		}

		// Toggle string state
		if ch == '"' && !inSingleComment && !inMultiComment {
			inString = !inString

			result.WriteByte(ch)

			continue
		}

		// Skip comments
		if !inString {
			// Start of single-line comment
			if !inMultiComment && i+1 < len(data) && ch == '/' && data[i+1] == '/' {
				inSingleComment = true

				i++ // Skip next '/'

				continue
			}

			// Start of multi-line comment
			if !inSingleComment && i+1 < len(data) && ch == '/' && data[i+1] == '*' {
				inMultiComment = true

				i++ // Skip next '*'

				continue
			}

			// End of multi-line comment
			if inMultiComment && i+1 < len(data) && ch == '*' && data[i+1] == '/' {
				inMultiComment = false

				i++ // Skip next '/'

				continue
			}

			// End of single-line comment
			if inSingleComment && (ch == '\n' || ch == '\r') {
				inSingleComment = false

				result.WriteByte(ch) // Keep newline

				continue
			}

			// Skip content inside comments
			if inSingleComment || inMultiComment {
				continue
			}
		}

		// Normal character
		result.WriteByte(ch)
	}

	return result.Bytes()
}
