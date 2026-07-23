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
	divider := strings.Repeat("─", 32)
	require.Contains(t, result, "RESULT")
	require.Contains(t, result, "│ First line")
	require.Contains(t, result, "│ \n│ Second line")
	require.Equal(t, 1, strings.Count(result, divider))
	require.Less(t, strings.Index(result, divider), strings.Index(result, "RESULT"))
}
