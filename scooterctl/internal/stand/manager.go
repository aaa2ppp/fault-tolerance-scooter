package stand

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/docker/docker/api/types/image"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/config"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/fault"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/iostreams"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/project"
)

// Runtime is the boundary between course workflows and their local execution environment.
type Runtime interface {
	Close() error
	Check(context.Context) error
	Ensure(context.Context, *project.State, io.Writer) error
	Kubeconfig(context.Context, *project.State) ([]byte, error)
	Status(context.Context, *project.State) (project.RuntimeStatus, error)
	Build(context.Context, string, config.Service, io.Writer) (string, error)
	Import(context.Context, *project.State, string, io.Writer) error
	ImageInspect(context.Context, string) (image.InspectResponse, error)
	Pull(context.Context, string, io.Writer) (image.InspectResponse, error)
	Stop(context.Context, *project.State) error
	Destroy(context.Context, *project.State) error
	Exec(context.Context, *project.State, []string, io.Reader, io.Writer, io.Writer) error
	Logs(context.Context, *project.State, io.Writer) error
	Drain(context.Context, *project.State, io.Writer) error
	Uncordon(context.Context, *project.State, io.Writer) error
}

// Interface is consumed by commands; implementations never depend on Cobra.
type Interface interface {
	Fault(context.Context, fault.Options) error
	Close() error
	Up(context.Context, []config.Service) error
	Build(context.Context, []config.Service) error
	Deploy(context.Context, []config.Service) error
	Status(context.Context, string) error
	Doctor(context.Context) error
	Logs(context.Context, config.Service, bool, int64) error
	Control(context.Context, string, []config.Service) error
	Stop(context.Context) error
	Destroy(context.Context) error
	Reset(context.Context) error
	Kubectl(context.Context, []string) error
	Preload(context.Context, bool) error
}

type Manager struct {
	Config  config.Config
	Runtime Runtime
	Store   project.Store
	Streams iostreams.IOStreams
}

func New(c config.Config, runtime Runtime, streams iostreams.IOStreams) *Manager {
	return &Manager{
		Config:  c,
		Runtime: runtime,
		Store: project.Store{
			Dir: c.StateDir(),
		},
		Streams: streams,
	}
}

func (m *Manager) Close() error {
	return m.Runtime.Close()
}

func (m *Manager) load(create bool) (*project.State, error) {
	state, err := m.Store.Load()
	if err != nil {
		return nil, err
	}
	if state == nil {
		if !create {
			return nil, fmt.Errorf("stand is not initialized; run scooterctl up")
		}
		state, err = project.NewState(m.Config)
		if err != nil {
			return nil, err
		}
		if err = m.Store.Save(state); err != nil {
			return nil, err
		}
	}
	return state, nil
}

func (m *Manager) compatible(s *project.State) error {
	if s.Name != m.Config.Name || s.Runtime != m.Config.Runtime {
		return fmt.Errorf("runtime configuration differs from the saved stand; restore scooter.yaml or explicitly run scooterctl destroy before recreating it")
	}
	return nil
}

func (m *Manager) running(ctx context.Context) (*project.State, error) {
	s, err := m.load(false)
	if err != nil {
		return nil, err
	}
	if err = m.compatible(s); err != nil {
		return nil, err
	}
	if !slices.Equal(s.PortBindings(), m.Config.PortBindings()) {
		return nil, fmt.Errorf("published service ports changed; run scooterctl up to update the container while preserving cluster data")
	}
	status, err := m.Runtime.Status(ctx, s)
	if err != nil {
		return nil, err
	}
	if !status.Running {
		return nil, fmt.Errorf("stand is stopped; run scooterctl up")
	}
	return s, nil
}
