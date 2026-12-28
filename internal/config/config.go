package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/samarth-sangam/go-git-local-stats/internal/color"
)

const (
	fileChmod             = 0600
	defaultConfigFileName = ".go-git-local-stats"
)

var (
	utf8BOM = []byte{0xEF, 0xBB, 0xBF}

	FileCannotBeAccessed = NewFileErr("File cannot be accessed")
	FileCannotBeRead     = NewFileErr("File cannot be read")
	FileCannotBeWritten  = NewFileErr("File cannot be written")
	FileIsInvalid        = NewFileErr("File is not valid JSON")
	DirCannotBeAccessed  = NewFileErr("Directory cannot be accessed")
)

type FileErr string

func (e *FileErr) Error() string {
	if e == nil {
		return ""
	}
	return string(*e)
}

func NewFileErr(message string) *FileErr {
	err := FileErr(message)
	return &err
}

type FileError struct {
	Kind *FileErr
	Path string
	Err  error
}

func (err *FileError) Error() string {
	if err.Err == nil {
		return fmt.Sprintf("%s (%s)", err.Kind, err.Path)
	}
	return fmt.Sprintf("%s (%s): %v", err.Kind, err.Path, err.Err)
}

func (err *FileError) Unwrap() error {
	return err.Err
}

func (err *FileError) Is(target error) bool {
	targetKind, ok := target.(*FileErr)
	return ok &&
		targetKind != nil &&
		err.Kind != nil &&
		*targetKind == *err.Kind
}

type Config struct {
	Repositories []string `json:"repositories"`
	Exclude      []string `json:"exclude"`
	Emails       []string `json:"emails"`
	Heatmap      Heatmap  `json:"heatmap,omitzero"`
}

func (c Config) validateExclude() error {
	for _, name := range c.Exclude {
		if strings.ContainsAny(name, `/\`) {
			return fmt.Errorf("exclude entry %q must be a folder name, not a path", name)
		}
		if name == "." || name == ".." {
			return fmt.Errorf("exclude entry %q is not a folder name", name)
		}
	}
	return nil
}

type Heatmap struct {
	Levels []color.Level `json:"levels,omitzero"`
	Today  string        `json:"today,omitzero"`
}

func (h Heatmap) Palette() (*color.Palette, error) {
	return color.NewPalette(h.Levels, h.Today)
}

func validateEmail(email string) error {
	if strings.ContainsFunc(email, unicode.IsSpace) {
		return fmt.Errorf("email entry %q must not contain spaces", email)
	}

	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || strings.Contains(domain, "@") {
		return fmt.Errorf("email entry %q is not an email address", email)
	}

	return nil
}

func (c Config) validateEmails() error {
	for _, email := range c.Emails {
		if err := validateEmail(email); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) AddEmail(email string) (bool, error) {
	email = NormalizeEmail(email)
	if err := validateEmail(email); err != nil {
		return false, err
	}

	for _, e := range c.Emails {
		if strings.EqualFold(e, email) {
			return false, nil
		}
	}

	c.Emails = append(c.Emails, email)
	return true, nil
}

func (c *Config) RemoveEmail(email string) bool {
	email = NormalizeEmail(email)
	before := len(c.Emails)
	c.Emails = slices.DeleteFunc(c.Emails, func(e string) bool {
		return strings.EqualFold(e, email)
	})
	return len(c.Emails) < before
}

func DefaultExclude() []string {
	return []string{"node_modules", "vendor"}
}

func Default() Config {
	return Config{Repositories: []string{}, Exclude: DefaultExclude(), Emails: []string{}}
}

func isJson(data []byte) bool {
	for line := range bytes.Lines(data) {
		line = bytes.TrimSpace(line)
		if len(line) > 0 && bytes.ContainsAny(line[:1], `{}[]"`) {
			return true
		}
	}

	return false
}

func clean(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}

		if _, ok := seen[item]; ok {
			continue
		}

		seen[item] = struct{}{}
		out = append(out, item)
	}

	return out
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func cleanEmails(emails []string) []string {
	out := make([]string, 0, len(emails))
	seen := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		email = NormalizeEmail(email)
		if email == "" {
			continue
		}

		if _, ok := seen[email]; ok {
			continue
		}

		seen[email] = struct{}{}
		out = append(out, email)
	}

	return out
}

func saveAndReturn(filePath string, config Config) (Config, error) {
	if err := Save(filePath, config); err != nil {
		return Config{}, err
	}

	return config, nil
}

func Save(filePath string, config Config) error {
	if config.Repositories == nil {
		config.Repositories = []string{}
	}

	if config.Exclude == nil {
		config.Exclude = []string{}
	}

	if config.Emails == nil {
		config.Emails = []string{}
	}

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config); err != nil {
		return &FileError{Kind: FileCannotBeWritten, Path: filePath, Err: err}
	}

	if err := os.WriteFile(filePath, buffer.Bytes(), fileChmod); err != nil {
		return &FileError{Kind: FileCannotBeWritten, Path: filePath, Err: err}
	}

	return nil
}

func decode(data []byte) (Config, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Config{}, errors.New("unexpected content after the config object")
	}

	cfg.Repositories = clean(cfg.Repositories)
	if cfg.Exclude == nil {
		cfg.Exclude = DefaultExclude()
	} else {
		cfg.Exclude = clean(cfg.Exclude)
		if err := cfg.validateExclude(); err != nil {
			return Config{}, err
		}
	}

	if cfg.Emails == nil {
		cfg.Emails = []string{}
	} else {
		cfg.Emails = cleanEmails(cfg.Emails)
		if err := cfg.validateEmails(); err != nil {
			return Config{}, err
		}
	}

	if _, err := cfg.Heatmap.Palette(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func Load(filePath string) (Config, error) {
	raw, err := os.ReadFile(filePath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		raw = nil
	case errors.Is(err, fs.ErrPermission):
		return Config{}, &FileError{Kind: FileCannotBeAccessed, Path: filePath, Err: err}
	case err != nil:
		return Config{}, &FileError{Kind: FileCannotBeRead, Path: filePath, Err: err}
	}

	data := bytes.TrimSpace(bytes.TrimPrefix(raw, utf8BOM))

	if len(data) == 0 {
		return saveAndReturn(filePath, Default())
	}

	if !isJson(data) {
		config := Config{
			Repositories: clean(strings.Split(string(data), "\n")),
			Exclude:      DefaultExclude(),
			Emails:       []string{},
		}

		return saveAndReturn(filePath, config)
	}

	cfg, err := decode(data)
	if err != nil {
		return Config{}, &FileError{Kind: FileIsInvalid, Path: filePath, Err: err}
	}
	return cfg, nil
}

func GetDefaultFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", &FileError{
			Kind: DirCannotBeAccessed,
			Path: home,
			Err:  err,
		}
	}

	defaultFilePath := filepath.Join(home, defaultConfigFileName)

	return defaultFilePath, nil
}
