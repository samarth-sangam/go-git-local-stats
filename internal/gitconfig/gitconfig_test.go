package gitconfig

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestGlobalEmail(t *testing.T) {
	setGlobalConfig := func(t *testing.T, content string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "gitconfig")
		assert.NoError(t, os.WriteFile(path, []byte(content), 0600))
		t.Setenv("GIT_CONFIG_GLOBAL", path)
		t.Chdir(t.TempDir())
	}

	t.Run("returns the global email", func(t *testing.T) {
		setGlobalConfig(t, "[user]\n\temail = global@example.com\n")

		got, err := GitEmail()
		assert.NoError(t, err)
		assert.Equal(t, got, "global@example.com")
	})

	t.Run("ignores the repository email", func(t *testing.T) {
		setGlobalConfig(t, "[user]\n\temail = global@example.com\n")
		assert.NoError(t, exec.Command("git", "init").Run())
		assert.NoError(t, exec.Command("git", "config", "user.email", "repo@example.com").Run())

		got, err := GitEmail()
		assert.NoError(t, err)
		assert.Equal(t, got, "global@example.com")
	})

	t.Run("not configured", func(t *testing.T) {
		setGlobalConfig(t, "")

		_, err := GitEmail()
		assert.ErrorIs(t, err, EmailNotConfigured)
	})

	t.Run("invalid config is not reported as unset", func(t *testing.T) {
		setGlobalConfig(t, "[user\n")

		_, err := GitEmail()
		assert.Error(t, err)
		assert.NotErrorIs(t, err, EmailNotConfigured)
	})
}
