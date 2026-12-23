// Package infrastructure holds the scaffolding module's adapters: the kit's files (embedded in the
// binary, or a directory for kit development), the TOML manifest decoder, the project's filesystem and git.
package infrastructure

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	agenticprojectstandard "github.com/wanjala-dev/agentic-project-standard"
	"github.com/wanjala-dev/agentic-project-standard/cli/internal/modules/scaffolding/domain"
)

// Kits loads a kit: the one embedded in the binary, or a kit directory (--kit, $APS_KIT_DIR) for kit
// development.
type Kits struct{}

// Load implements application.KitSource. dir "" means the embedded kit.
func (Kits) Load(dir string) (*domain.Kit, error) {
	if dir == "" {
		return LoadKit(agenticprojectstandard.Kit())
	}
	return LoadKit(os.DirFS(dir))
}

// decode reads one TOML manifest strictly: an unknown key is an error, so a typo can't be ignored.
func decode(fsys fs.FS, name string, v any) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return fmt.Errorf("%s: %s", name, strings.TrimSpace(strict.String()))
		}
		var de *toml.DecodeError
		if errors.As(err, &de) {
			row, col := de.Position()
			return fmt.Errorf("%s:%d:%d: %w", name, row, col, err)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// LoadKit reads kit.toml, VERSION and every layer manifest, and validates them.
func LoadKit(fsys fs.FS) (*domain.Kit, error) {
	k := &domain.Kit{FS: fsys, Layers: map[string]*domain.LayerManifest{}}
	v, err := fs.ReadFile(fsys, "VERSION")
	if err != nil {
		return nil, fmt.Errorf("reading the kit's VERSION: %w", err)
	}
	k.Version = strings.TrimSpace(string(v))
	if err := decode(fsys, domain.KitManifestPath, &k.Manifest); err != nil {
		return nil, err
	}
	if err := k.DeriveValues(); err != nil {
		return nil, fmt.Errorf("%s: %w", domain.KitManifestPath, err)
	}
	paths, err := k.Manifest.CandidateLayerPaths()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", domain.KitManifestPath, err)
	}
	for _, p := range paths {
		name := p + ".toml"
		if _, err := fs.Stat(fsys, name); err != nil {
			continue
		}
		m := &domain.LayerManifest{}
		if err := decode(fsys, name, m); err != nil {
			return nil, err
		}
		k.Layers[p] = m
	}
	if err := k.Check(); err != nil {
		return nil, fmt.Errorf("invalid kit manifest: %w", err)
	}
	return k, nil
}
