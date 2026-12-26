package color

import (
	"io"
	"os"

	"golang.org/x/term"
)

const (
	Auto            = "auto"
	Always          = "always"
	Never           = "never"
	envVariableName = "NO_COLOR"
)

func isTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func Enabled(mode string, out io.Writer) bool {
	return decide(mode, os.Getenv(envVariableName), os.Getenv("TERM"), isTerminal(out))
}

func decide(mode, noColor, termName string, terminal bool) bool {
	switch mode {
	case Always:
		return true
	case Never:
		return false
	}
	return terminal && noColor == "" && termName != "dumb"
}
