package cmd

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

func TestRootCmdAndAllSubCmdsHaveHelp(t *testing.T) {
	assertCommandHelp(t, rootCmd)
}

func assertCommandHelp(t *testing.T, cmd *cobra.Command) {
	t.Run(cmd.Name(), func(t *testing.T) {
		assert.NotEmpty(t, cmd.Use, "missing Use")
		assert.NotEmpty(t, cmd.Short, "missing Short")
		for _, subCmd := range cmd.Commands() {
			assertCommandHelp(t, subCmd)
		}
	})
}
