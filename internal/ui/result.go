package ui

import (
	"fmt"
	"io"
)

type ResultWriter struct {
	output    io.Writer
	lineStart bool
}

func NewResultWriter(output io.Writer) *ResultWriter {
	fmt.Fprintln(output, RenderResultTitle())
	return &ResultWriter{output: output, lineStart: true}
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
	_, err := fmt.Fprintln(writer.output)
	return err
}
