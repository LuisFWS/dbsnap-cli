package ui

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResultWriterGroupsMultilineOutput(t *testing.T) {
	output := &bytes.Buffer{}
	writer := newResultWriter(output, 32)
	_, err := fmt.Fprint(writer, "First line\n\nSecond line\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	result := output.String()
	require.Contains(t, result, "RESULT")
	require.Contains(t, result, "│ First line")
	require.Contains(t, result, "│ \n│ Second line")
	require.Contains(t, result, strings.Repeat("─", 32))
	require.Less(t, strings.Index(result, "Second line"), strings.Index(result, strings.Repeat("─", 32)))
}
