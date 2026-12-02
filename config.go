package yeth

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// ConfigFileName is the base name of the per-application configuration file.
const ConfigFileName = "yeth.toml"

// DependencyKind distinguishes an application dependency from a path
// dependency.
type DependencyKind int

const (
	// DependencyApp is a dependency on another application, referenced by name.
	DependencyApp DependencyKind = iota
	// DependencyPath is a dependency on a file or directory, referenced by path.
	DependencyPath
)

// String returns the configuration spelling of the dependency kind.
func (k DependencyKind) String() string {
	switch k {
	case DependencyApp:
		return "app"
	case DependencyPath:
		return "path"
	default:
		return "unknown"
	}
}

// Dependency is a single entry from an application's dependencies list.
type Dependency struct {
	Kind DependencyKind // app or path
	// Name is the dependency exactly as declared: the app name for an app
	// dependency, or the declared path for a path dependency. It is not trimmed
	// or cleaned.
	Name string
	// Path is the absolute, cleaned path for a path dependency, and empty for an
	// app dependency.
	Path string
}

// App is a single application loaded from a yeth.toml file.
type App struct {
	Name         string
	Dir          string // absolute
	Dependencies []Dependency
	Excludes     []ExcludePattern
}

// config mirrors the yeth.toml schema. BurntSushi/toml ignores unknown keys,
// so extra fields are tolerated.
type config struct {
	App struct {
		Dependencies []string `toml:"dependencies"`
		Exclude      []string `toml:"exclude"`
	} `toml:"app"`
}

// LoadApp loads and validates the application in dir.
//
// dir is resolved to an absolute path; the application name is its base name.
// The yeth.toml file in that directory is read and decoded. The schema requires
// both the [app] table and a dependencies key (present even when the list is
// empty); a missing dependencies key is an error. Unknown keys are ignored.
// Each dependency is classified as an app or path dependency, and each exclude
// entry is parsed relative to the application directory.
func LoadApp(dir string) (*App, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", dir, err)
	}
	configPath := filepath.Join(absDir, ConfigFileName)
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", configPath, err)
	}

	var cfg config
	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", configPath, err)
	}
	if !md.IsDefined("app", "dependencies") {
		return nil, fmt.Errorf("parse %s: missing dependencies", configPath)
	}

	app := &App{
		Name: filepath.Base(absDir),
		Dir:  absDir,
	}
	for _, dep := range cfg.App.Dependencies {
		if strings.ContainsRune(dep, 0) {
			return nil, fmt.Errorf("%s: dependency %q contains a null byte", configPath, dep)
		}
		d, err := classifyDependency(dep, absDir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", configPath, err)
		}
		app.Dependencies = append(app.Dependencies, d)
	}
	for _, pat := range cfg.App.Exclude {
		ep, err := ParseExclude(pat, absDir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", configPath, err)
		}
		app.Excludes = append(app.Excludes, ep)
	}
	return app, nil
}

// classifyDependency classifies a single dependency string. A string containing
// "/" or starting with "." is a path dependency, resolved against appDir to an
// absolute cleaned path; otherwise it is an app dependency referenced by name.
func classifyDependency(dep string, appDir string) (Dependency, error) {
	if strings.Contains(dep, "/") || strings.HasPrefix(dep, ".") {
		abs, err := filepath.Abs(filepath.Join(appDir, dep))
		if err != nil {
			return Dependency{}, fmt.Errorf("dependency %q: %w", dep, err)
		}
		return Dependency{
			Kind: DependencyPath,
			Name: dep,
			Path: filepath.Clean(abs),
		}, nil
	}
	return Dependency{
		Kind: DependencyApp,
		Name: dep,
	}, nil
}
