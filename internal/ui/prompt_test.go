package ui

import (
	"errors"
	"testing"

	"github.com/charmbracelet/huh"
	"github.com/stretchr/testify/require"
)

func TestNormalizeFormErrorTreatsUserAbortAsExit(t *testing.T) {
	err := normalizeFormError(huh.ErrUserAborted)

	require.ErrorIs(t, err, ErrExit)
	require.False(t, errors.Is(err, ErrBack))
}
