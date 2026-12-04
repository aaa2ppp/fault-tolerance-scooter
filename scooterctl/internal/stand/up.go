package stand

import (
	"context"
	"fmt"
	"time"

	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/config"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/env"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/kube"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/project"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func (m *Manager) Up(ctx context.Context, services []config.Service) (err error) {
	unlock, err := m.Store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err = m.Runtime.Check(ctx); err != nil {
		return err
	}
	state, err := m.load(true)
	if err != nil {
		return err
	}
	if state.Reset != nil {
		return fmt.Errorf("сброс данных не завершён; выполните scooterctl reset --yes")
	}
	if err = m.compatible(state); err != nil {
		return err
	}
	defer func() {
		if err != nil && ctx.Err() == nil {
			diagnosticCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			fmt.Fprintln(m.Streams.ErrOut, "Startup failed. Diagnostics:")
			_ = m.Runtime.Logs(diagnosticCtx, state, m.Streams.ErrOut)
			if client, e := kube.New(m.Config.Kubeconfig()); e == nil {
				client.Diagnostics(diagnosticCtx, services, m.Streams.ErrOut)
			}
		}
	}()
	state.Bindings = m.Config.PortBindings()
	if err = m.Store.Save(state); err != nil {
		return err
	}
	fmt.Fprintln(m.Streams.Out, "Starting one k3s node")
	if err = m.Runtime.Ensure(ctx, state, m.Streams.Out); err != nil {
		return err
	}
	data, err := m.Runtime.Kubeconfig(ctx, state)
	if err != nil {
		return err
	}
	if err = kube.WriteConfig(data, m.Config.Kubeconfig(), state.Runtime.Ports.API); err != nil {
		return err
	}
	client, err := kube.New(m.Config.Kubeconfig())
	if err != nil {
		return err
	}
	if err = client.WaitNode(ctx); err != nil {
		return err
	}
	if err = m.Runtime.Uncordon(ctx, state, m.Streams.Out); err != nil {
		return err
	}
	if err = m.build(ctx, state, services); err != nil {
		return err
	}
	if err = m.deploy(ctx, state, services, client); err != nil {
		return err
	}
	fmt.Fprintln(m.Streams.Out, "Стенд запущен; сервисы готовы")
	m.addresses()
	fmt.Fprintln(m.Streams.Out, "Kafka UI: http://localhost:18090\nБД и etcd опубликованы локально: scooterctl access")
	return nil
}

func (m *Manager) addresses() {
	for _, service := range m.Config.Services {
		if service.GRPC.Host != 0 {
			fmt.Fprintf(
				m.Streams.Out,
				"%s: gRPC 127.0.0.1:%d, admin http://127.0.0.1:%d/healthcheck/live\n",
				service.Name,
				service.GRPC.Host,
				service.Admin.Host,
			)
		}
	}
	p := m.Config.Runtime.Ports
	fmt.Fprintf(
		m.Streams.Out,
		"\nHTTP:    http://localhost:%d/v1/echo\nSwagger: http://localhost:%d/docs/\ngRPC:    127.0.0.1:%d\nAdmin:   http://localhost:%d/healthcheck/live\n",
		p.HTTP,
		p.HTTP,
		p.GRPC,
		p.Admin,
	)
}

func (m *Manager) build(ctx context.Context, state *project.State, services []config.Service) error {
	for _, service := range services {
		fmt.Fprintf(m.Streams.Out, "Building %s\n", service.Name)
		image, err := m.Runtime.Build(ctx, m.Config.Root, service, m.Streams.Out)
		if err != nil {
			return err
		}
		state.Images[service.Name] = image
		if err = m.Store.Save(state); err != nil {
			return err
		}
	}
	return nil
}

type renderedService struct {
	cfg     config.Service
	image   string
	objects []*unstructured.Unstructured
}

type deployment struct {
	envoy    []*unstructured.Unstructured
	deps     kube.DependencyResources
	services []renderedService
	hasDeps  bool
}

func (m *Manager) plan(state *project.State, services []config.Service) (*deployment, error) {
	envoy, err := kube.RenderEnvoy(m.Config)
	if err != nil {
		return nil, err
	}
	d := &deployment{envoy: envoy}

	for _, svc := range services {
		image := state.Images[svc.Name]
		if image == "" {
			return nil, fmt.Errorf("%s has no built image; run scooterctl build %s", svc.Name, svc.Name)
		}
		objects, err := kube.Render(m.Config.Root, svc, image)
		if err != nil {
			return nil, err
		}
		d.services = append(d.services, renderedService{cfg: svc, image: image, objects: objects})
	}

	if kube.NeedsDependencies(services) {
		deps, err := kube.RenderDependencies(m.Config.Root)
		if err != nil {
			return nil, err
		}
		d.deps = deps
		d.hasDeps = true
	}

	return d, nil
}

func (m *Manager) deploy(ctx context.Context, state *project.State, services []config.Service, client *kube.Client) error {
	d, err := m.plan(state, services)
	if err != nil {
		return err
	}

	if err := m.importImages(ctx, state, d); err != nil {
		return err
	}

	if err := m.applyEnvoy(ctx, d.envoy, client); err != nil {
		return err
	}

	if d.hasDeps {
		if err := m.applyDependencies(ctx, d.deps.Infrastructure, client); err != nil {
			return err
		}
		if err := m.applyMigrations(ctx, d.deps.Migrations, d.deps.JobName, client); err != nil {
			return err
		}
		if err := m.initValkey(ctx, state, client); err != nil {
			return err
		}
	}

	return m.applyServices(ctx, d.services, client)
}

var needPreload = env.OnEnv("PRELOAD", true)

func (m *Manager) importImages(ctx context.Context, state *project.State, d *deployment) error {
	var images []string

	if needPreload {
		images = append(images, m.Config.Infra...)
		images = append(images, kube.Images(d.envoy)...)
		images = append(images, kube.Images(d.deps.Infrastructure)...)
		images = append(images, kube.Images(d.deps.Migrations)...)

		if err := m.pullImages(ctx, images); err != nil {
			return err
		}
	}

	for _, s := range d.services {
		images = append(images, s.image)
	}

	return m.importToKube(ctx, state, images)
}

func (m *Manager) pullImages(ctx context.Context, images []string) error {
	for _, ref := range images {
		if _, err := m.Runtime.Pull(ctx, ref, m.Streams.Out); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) applyEnvoy(
	ctx context.Context,
	envoy []*unstructured.Unstructured,
	client *kube.Client,
) error {
	if err := client.Apply(ctx, envoy, m.Streams.Out); err != nil {
		return err
	}
	service := kube.EnvoyService()
	start := time.Now()
	if err := client.WaitDeployment(ctx, service); err != nil {
		return err
	}
	fmt.Fprintf(m.Streams.Out, "deployment/%s ready after %v\n", service.Deployment, time.Since(start).Round(time.Second))
	return nil
}

func (m *Manager) initValkey(
	ctx context.Context,
	state *project.State,
	client *kube.Client,
) error {
	if err := client.WaitValkeyRunning(ctx); err != nil {
		return err
	}
	bootstrap := []string{"kubectl", "-n", "scooterflow", "exec", "valkey-0", "--", "sh", "-ec", kube.BootstrapValkey}
	if err := m.Runtime.Exec(ctx, state, bootstrap, nil, m.Streams.Out, m.Streams.ErrOut); err != nil {
		return fmt.Errorf("инициализация Valkey: %w", err)
	}
	if err := client.WaitValkey(ctx); err != nil {
		return err
	}
	return nil
}

func (m *Manager) applyDependencies(
	ctx context.Context,
	deps []*unstructured.Unstructured,
	client *kube.Client,
) error {
	if err := client.Apply(ctx, deps, m.Streams.Out); err != nil {
		return err
	}

	if err := client.WaitDeployments(ctx, "scooterflow", []string{
		"rental-postgres",
		"pricing-postgres",
		"profile-postgres",
		"scooter-postgres",
		"rental-kafka",
		"config-etcd",
		"akhq",
	}, m.Streams.Out); err != nil {
		return err
	}

	return nil
}

func (m *Manager) applyMigrations(
	ctx context.Context,
	migrations []*unstructured.Unstructured,
	jobName string,
	client *kube.Client,
) error {
	if err := client.Apply(ctx, migrations, m.Streams.Out); err != nil {
		return err
	}
	start := time.Now()
	if err := client.WaitJob(ctx, "scooterflow", jobName); err != nil {
		return err
	}
	fmt.Fprintf(m.Streams.Out, "job/%s done in %v\n", jobName, time.Since(start).Round(time.Second))
	return nil
}

func (m *Manager) applyServices(
	ctx context.Context,
	services []renderedService,
	client *kube.Client,
) error {
	for _, service := range services {
		fmt.Fprintf(m.Streams.Out, "Deploying %s (%s)\n", service.cfg.Name, service.image)
		if err := client.Apply(ctx, service.objects, m.Streams.Out); err != nil {
			return err
		}
		start := time.Now()
		if err := client.WaitDeployment(ctx, service.cfg); err != nil {
			return err
		}
		fmt.Fprintf(m.Streams.Out, "deployment/%s ready after %v\n", service.cfg.Deployment, time.Since(start).Round(time.Second))
	}
	return nil
}
