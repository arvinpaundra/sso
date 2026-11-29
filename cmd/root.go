// Package cmd holds the command line entry points.
package cmd

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:          "sso",
	SilenceUsage: true,
}

// Execute runs the command named on the command line.
func Execute() error {
	return rootCmd.Execute()
}
