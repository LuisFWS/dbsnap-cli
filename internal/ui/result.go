package ui

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

type ResultWriter struct {
	output       io.Writer
	lineStart    bool
	dividerWidth int
}

func NewResultWriter(output io.Writer) *ResultWriter {
	return newResultWriter(output, resultDividerWidth(output))
}

func newResultWriter(output io.Writer, dividerWidth int) *ResultWriter {
	fmt.Fprintln(output, RenderResultTitle())
	return &ResultWriter{output: output, lineStart: true, dividerWidth: dividerWidth}
}

func (writer *ResultWriter) Write(content []byte) (int, error) {
	written := 0
	for _, character := range content {
		if writer.lineStart {
			if _, err := io.WriteString(writer.output, RenderResultPrefix()); err != nil {
				return written, err
			}
			writer.lineStart = false
		}
		if _, err := writer.output.Write([]byte{character}); err != nil {
			return written, err
		}
		written++
		if character == '\n' {
			writer.lineStart = true
		}
	}
	return written, nil
}

func (writer *ResultWriter) Close() error {
	if !writer.lineStart {
		if _, err := fmt.Fprintln(writer.output); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(writer.output); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer.output, RenderResultDivider(writer.dividerWidth)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(writer.output)
	return err
}

func resultDividerWidth(output io.Writer) int {
	const fallbackWidth = 60

	file, ok := output.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return fallbackWidth
	}

	width, _, err := term.GetSize(int(file.Fd()))
	if err != nil || width <= 1 {
		return fallbackWidth
	}

	// Leave the final terminal column empty to prevent automatic line wrapping.
	return width - 1
}
