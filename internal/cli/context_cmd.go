package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newContextCommand(ctx *appContext) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "context",
		Short: "Manage named auth contexts",
		Long: "Contexts are isolated credential and app stores. The default context maps to the " +
			"config directory root; named contexts live in contexts/<name> and are selected with " +
			"ads context use or --context on any command.",
	}
	cmd.AddCommand(
		newContextListCommand(ctx),
		newContextUseCommand(ctx),
		newContextCurrentCommand(ctx),
		newContextCreateCommand(ctx),
		newContextRemoveCommand(ctx),
	)
	return cmd
}

func newContextListCommand(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured contexts",
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := ctx.Store()
			if err != nil {
				return err
			}
			active, err := store.ActiveContext()
			if err != nil {
				return err
			}
			names, err := store.ListContexts()
			if err != nil {
				return err
			}
			rows := []map[string]any{}
			for _, name := range names {
				cstore, err := store.Context(name)
				if err != nil {
					return err
				}
				_, credErr := cstore.LoadCredentials()
				apps, _ := cstore.LoadApps()
				rows = append(rows, map[string]any{
					"name":            name,
					"active":          name == active,
					"has_credentials": credErr == nil,
					"has_apps":        len(apps.Apps) > 0,
				})
			}
			return ctx.Print(map[string]any{"active": active, "contexts": rows})
		},
	}
}

func newContextUseCommand(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "use <name>",
		Short: "Set the active context",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			store, err := ctx.Store()
			if err != nil {
				return err
			}
			names, err := store.ListContexts()
			if err != nil {
				return err
			}
			if !containsString(names, name) {
				return fmt.Errorf("unknown context %q; see ads context list", name)
			}
			if err := store.SetActiveContext(name); err != nil {
				return err
			}
			return ctx.Print(map[string]any{"ok": true, "context": name})
		},
	}
}

func newContextCurrentCommand(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Print the active context",
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := ctx.Store()
			if err != nil {
				return err
			}
			active, err := store.ActiveContext()
			if err != nil {
				return err
			}
			return ctx.Print(map[string]any{"context": active})
		},
	}
}

func newContextCreateCommand(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "create <name>",
		Short: "Create a context and make it active",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			store, err := ctx.Store()
			if err != nil {
				return err
			}
			cstore, err := store.Context(name)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(cstore.Dir(), 0o700); err != nil {
				return err
			}
			if err := store.SetActiveContext(name); err != nil {
				return err
			}
			return ctx.Print(map[string]any{"ok": true, "context": name, "config_dir": cstore.Dir(), "active": true})
		},
	}
}

func newContextRemoveCommand(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a context and its local config",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			store, err := ctx.Store()
			if err != nil {
				return err
			}
			if err := store.RemoveContext(name); err != nil {
				return err
			}
			return ctx.Print(map[string]any{"ok": true, "context": name, "removed": true})
		},
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
