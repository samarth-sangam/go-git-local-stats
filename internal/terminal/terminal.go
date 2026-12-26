package terminal

import (
	"io"
	"os"

	"golang.org/x/term"
)

func Width(out io.Writer) int {
	f, ok := out.(*os.File)
	if !ok {
		return 0
	}

	width, _, err := term.GetSize(int(f.Fd()))
	if err != nil {
		return 0
	}

	return width
}
