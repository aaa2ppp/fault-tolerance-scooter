package stand

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/image"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/kube"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/project"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func (m *Manager) Preload(ctx context.Context, listOnly bool) error {
	images, err := m.getInfraImages()
	if err != nil {
		return err
	}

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

func (m *Manager) getInfraImages() ([]string, error) {
	var unstructured []*unstructured.Unstructured

	envoy, err := kube.RenderEnvoy(m.Config)
	if err != nil {
		return nil, err
	}
	unstructured = append(unstructured, envoy...)

	resources, err := kube.RenderDependencies(m.Config.Root)
	if err != nil {
		return nil, err
	}
	unstructured = append(unstructured, resources.Infrastructure...)
	unstructured = append(unstructured, resources.Migrations...)

	return append(m.Config.Infra, kube.Images(unstructured)...), nil
}

func (m *Manager) pullImages(ctx context.Context, images []string) error {
	for _, ref := range images {
		if _, err := m.Runtime.Pull(ctx, ref, m.Streams.Out); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) getKubeImages(ctx context.Context, state *project.State) (map[string]bool, error) {
	var buf bytes.Buffer
	if err := m.Runtime.Exec(ctx, state, []string{
		"ctr", "-n", "k8s.io", "images", "ls", "-q",
	}, nil, &buf, io.Discard); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	for line := range strings.SplitSeq(buf.String(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			seen[line] = true
		}
	}

	return seen, nil
}

func (m *Manager) importToKube(ctx context.Context, state *project.State, images []string) error {
	out := m.Streams.Out

	seen, err := m.getKubeImages(ctx, state)
	if err != nil {
		return err
	}

	canonical := func(ref string) string {
		named, err := reference.ParseAnyReference(ref)
		if err != nil {
			return ref
		}
		return named.String()
	}

importLoop:
	for _, ref := range images {
		info, err := m.Runtime.ImageInspect(ctx, ref)
		if err != nil {
			return err
		}
		for _, digest := range info.RepoDigests {
			if seen[canonical(digest)] {
				continue importLoop
			}
		}
		for _, tag := range info.RepoTags {
			if seen[canonical(tag)] {
				continue importLoop
			}
		}

		fmt.Fprintf(out, "Importing %s\n", ref)
		if err = m.Runtime.Import(ctx, state, canonical(ref), out); err != nil {
			return err
		}

		for _, digest := range info.RepoDigests {
			seen[canonical(digest)] = true
		}
		for _, tag := range info.RepoTags {
			seen[canonical(tag)] = true
		}
	}

	return nil
}
