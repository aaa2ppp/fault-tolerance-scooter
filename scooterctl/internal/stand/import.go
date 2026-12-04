package stand

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/distribution/reference"
	"github.com/f0rmul11/fault-tolerance-scooter/scooterctl/internal/project"
)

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
