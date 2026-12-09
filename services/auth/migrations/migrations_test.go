package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoSecretsInMigrations guards that a signing secret is never committed
// to the repository, because anyone who knows it can issue valid access tokens for
// any uid and role.
func TestNoSecretsInMigrations(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.sql")
	if err != nil {
		t.Fatalf("glob the migration files: %v", err)
	}

	if len(files) == 0 {
		t.Fatal("no migration files found")
	}

	knownSecrets := []string{
		"test-secret",
	}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}

		for _, secret := range knownSecrets {
			if strings.Contains(string(content), secret) {
				t.Errorf("%s contains the known secret %q; the app secret must come from the deploy config", file, secret)
			}
		}
	}
}

// TestVersionsAreUnique: the migrator refuses a directory where two files share a version and
// direction ("duplicate migration file"), and auth does not start.
func TestVersionsAreUnique(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.sql")
	if err != nil {
		t.Fatalf("glob the migration files: %v", err)
	}

	seen := map[string]string{}

	for _, file := range files {
		version, _, _ := strings.Cut(file, "_")
		direction := strings.TrimSuffix(file[strings.LastIndex(file[:len(file)-len(".sql")], ".")+1:], ".sql")
		key := version + "." + direction

		if other, ok := seen[key]; ok {
			t.Errorf("%s and %s share version %s", other, file, version)
		}

		seen[key] = file
	}
}
