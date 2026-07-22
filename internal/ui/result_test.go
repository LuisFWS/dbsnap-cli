package ui

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResultWriterGroupsMultilineOutput(t *testing.T) {
	output := &bytes.Buffer{}
	writer := NewResultWriter(output)
	_, err := fmt.Fprint(writer, "First line\n\nSecond line\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	result := output.String()
	require.Contains(t, result, "RESULT")
	require.Contains(t, result, "│ First line")
	require.Contains(t, result, "│ \n│ Second line")
}
