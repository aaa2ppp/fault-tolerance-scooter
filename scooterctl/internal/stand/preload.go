package stand

import (
	"context"
	"fmt"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/image"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/kube"
)

func (m *Manager) Preload(ctx context.Context, listOnly bool) error {
	envoy, err := kube.RenderEnvoy(m.Config)
	if err != nil {
		return err
	}
	deps, err := kube.RenderDependencies(m.Config.Root)
	if err != nil {
		return err
	}

	images := append([]string{}, m.Config.Infra...)
	images = append(images, kube.Images(envoy)...)
	images = append(images, kube.Images(deps.Infrastructure)...)
	images = append(images, kube.Images(deps.Migrations)...)

	for _, ref := range images {
		var info image.InspectResponse
		var err error

		if listOnly {
			info, err = m.Runtime.ImageInspect(ctx, ref)
			if err != nil && !errdefs.IsNotFound(err) {
				return err
			}
		} else {
			info, err = m.Runtime.Pull(ctx, ref, m.Streams.Out)
			if err != nil {
				return err
			}
		}

		if errdefs.IsNotFound(err) {
			fmt.Fprintf(m.Streams.Out, "%v -\n", ref)
		} else {
			fmt.Fprintf(m.Streams.Out, "%v %0.3f MiB\n", ref, float64(info.Size)/1024/1024)
		}
	}

	return nil
}
