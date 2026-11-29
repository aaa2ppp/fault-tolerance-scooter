package cmd

import (
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/iostreams"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/access"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/build"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/component"
	configcmd "github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/config"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/cordon"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/deploy"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/destroy"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/doctor"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/fault"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/homework"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/kubectl"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/load"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/logs"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/preload"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/reset"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/status"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/stop"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/up"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/pkg/cmd/util"
	"github.com/spf13/cobra"
)

func NewDefaultScooterctlCommand(streams iostreams.IOStreams, version string) *cobra.Command {
	flags := &util.ConfigFlags{}
	command := NewScooterctlCommand(util.NewFactory(flags), streams, version)
	flags.AddFlags(command.PersistentFlags())
	return command
}

// NewScooterctlCommand constructs the command tree without opening network connections.
func NewScooterctlCommand(f util.Factory, streams iostreams.IOStreams, version string) *cobra.Command {
	command := &cobra.Command{
		Use:           "scooterctl",
		Short:         "Develop and run the ScooterFlow course stand",
		Long:          "ScooterFlow: one k3s node, service builds, deployments and diagnostics.\nConfiguration: scooter.yaml in the project root.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	command.SetIn(streams.In)
	command.SetOut(streams.Out)
	command.SetErr(streams.ErrOut)
	command.AddCommand(up.NewCmdUp(f, streams))
	command.AddCommand(homework.New(f, streams))
	command.AddCommand(cordon.New(f, streams, true))
	command.AddCommand(cordon.New(f, streams, false))
	command.AddCommand(fault.NewCmdFault(f, streams))
	command.AddCommand(load.NewCmdLoad(f, streams))
	command.AddCommand(build.NewCmdBuild(f, streams))
	command.AddCommand(configcmd.NewCmdConfig(f, streams))
	command.AddCommand(deploy.NewCmdDeploy(f, streams))
	command.AddCommand(stop.NewCmdStop(f, streams))
	command.AddCommand(component.NewCmdControl(f, streams, "start"))
	command.AddCommand(component.NewCmdControl(f, streams, "restart"))
	command.AddCommand(component.NewCmdComponents(f, streams))
	command.AddCommand(access.NewCmdAccess(f, streams))
	command.AddCommand(access.NewCmdHosts(f, streams))
	command.AddCommand(destroy.NewCmdDestroy(f, streams))
	command.AddCommand(reset.NewCmdReset(f, streams))
	command.AddCommand(doctor.NewCmdDoctor(f, streams))
	command.AddCommand(status.NewCmdStatus(f, streams))
	command.AddCommand(logs.NewCmdLogs(f, streams))
	command.AddCommand(kubectl.NewCmdKubectl(f, streams))
	command.AddCommand(kubectl.NewCmdValkey(f, streams))
	command.AddCommand(preload.NewCmdPreload(f, streams))
	return command
}
