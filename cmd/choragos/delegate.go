// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sphragis-oss/choragos/internal/ipc"
)

// sendErr words a failed verb: the deck's own refusal as is, anything else as an unreachable deck.
func sendErr(verb string, err error) error {
	if errors.Is(err, ipc.ErrRefused) {
		return fmt.Errorf("%s %w", verb, err)
	}
	return fmt.Errorf("%s failed (is the deck running?): %w", verb, err)
}

func delegateCmd() *cobra.Command {
	var (
		to    []string
		task  string
		brief string
	)
	cmd := &cobra.Command{
		Use:     "delegate",
		Short:   "Delegate a task to one or more roles",
		GroupID: groupControl,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if len(to) == 0 {
				return fmt.Errorf("--to is required")
			}
			if strings.TrimSpace(task) == "" && brief == "" {
				return fmt.Errorf("--task or --brief is required")
			}
			if brief != "" {
				abs, err := absFileArg(brief)
				if err != nil {
					return fmt.Errorf("--brief: %w", err)
				}
				brief = abs
			}
			if err := ipc.Send(ipc.SocketPath(), ipc.Command{Cmd: "delegate", To: to, Task: task, Brief: brief}); err != nil {
				return sendErr("delegate", err)
			}
			cmd.Printf("delegated to %s\n", strings.Join(to, ", "))
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&to, "to", nil, "target role(s); repeat for parallel delegation")
	cmd.Flags().StringVar(&task, "task", "", "full task with context, file paths, and constraints")
	cmd.Flags().StringVar(&brief, "brief", "", "path to a brief file holding the full task; workers are pointed at it")
	return cmd
}
