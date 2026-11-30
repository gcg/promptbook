package store

import (
	"fmt"
	"os"
	"path/filepath"
)

const DirName = ".promptbook"

type ResolveOptions struct {
	CWD, DirFlag, EnvStoreDir, HomeDir string
}

type Location struct {
	StoreDir, WorkspaceDir, GitRoot string
	Exists                          bool
}

func Resolve(opts ResolveOptions) (Location, error) {
	cwd := opts.CWD
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return Location{}, fmt.Errorf("get working directory: %w", err)
		}
	}
	cwd = filepath.Clean(cwd)

	startDir := cwd
	if opts.DirFlag != "" {
		startDir = resolvePath(cwd, opts.DirFlag)
	}
	gitRoot := findGitRoot(startDir)

	if opts.EnvStoreDir != "" {
		storeDir := resolvePath(startDir, opts.EnvStoreDir)
		return Location{
			StoreDir:     storeDir,
			WorkspaceDir: filepath.Dir(storeDir),
			GitRoot:      gitRoot,
			Exists:       isDir(storeDir),
		}, nil
	}

	homeDir := opts.HomeDir
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir != "" {
		homeDir = filepath.Clean(homeDir)
	}

	for cur := startDir; ; {
		if candidate := filepath.Join(cur, DirName); isDir(candidate) {
			return Location{StoreDir: candidate, WorkspaceDir: cur, GitRoot: gitRoot, Exists: true}, nil
		}
		if (gitRoot != "" && cur == gitRoot) || (gitRoot == "" && homeDir != "" && cur == homeDir) {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}

	return Location{
		StoreDir:     filepath.Join(startDir, DirName),
		WorkspaceDir: startDir,
		GitRoot:      gitRoot,
	}, nil
}

func resolvePath(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(base, p))
}

func findGitRoot(start string) string {
	for cur := start; ; {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur
		}
		if parent := filepath.Dir(cur); parent == cur {
			return ""
		} else {
			cur = parent
		}
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
