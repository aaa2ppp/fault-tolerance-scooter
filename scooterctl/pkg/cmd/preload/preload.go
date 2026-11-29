package preload

import (
	"context"
	"time"

	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/config"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/iostreams"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/util"
	"github.com/spf13/cobra"
)

type PreloadOptions struct {
	util.Options
	listOnly bool
	services []config.Service
}

func NewPreloadOptions(streams iostreams.IOStreams) *PreloadOptions {
	options := &PreloadOptions{
		Options: util.NewOptions(streams),
	}
	options.Timeout = 15 * time.Minute
	return options
}

func NewCmdPreload(f util.Factory, streams iostreams.IOStreams) *cobra.Command {
	o := NewPreloadOptions(streams)
	command := &cobra.Command{
		Use:     "preload [--list]",
		Short:   "Preload required infrastructure images",
		Example: "  scooterctl preload --list\n",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.Complete(f, args); err != nil {
				return err
			}
			if err := o.Validate(); err != nil {
				return err
			}
			return o.Run(cmd.Context())
		},
	}
	o.AddFlags(command.Flags())
	command.Flags().BoolVarP(&o.listOnly, "list", "l", false, "List only")
	return command
}

func (o *PreloadOptions) Complete(f util.Factory, args []string) error {
	if err := o.Options.Complete(f); err != nil {
		return err
	}
	var err error
	return err
}

func (o *PreloadOptions) Validate() error {
	return o.Options.Validate()
}

func (o *PreloadOptions) Run(ctx context.Context) error {
	runner, err := o.NewStand()
	if err != nil {
		return err
	}
	defer runner.Close()
	ctx, cancel := o.Context(ctx)
	defer cancel()
	return runner.Preload(ctx, o.listOnly)
}
