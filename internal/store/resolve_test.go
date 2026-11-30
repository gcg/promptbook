package store

import (
	"os"
	"path/filepath"
	"testing"
)

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", path, err)
	}
}

func TestResolveEnvStoreDir(t *testing.T) {
	root := t.TempDir()
	custom := filepath.Join(root, "custom-store")
	mustMkdirAll(t, custom)

	loc, err := Resolve(ResolveOptions{
		CWD:         root,
		EnvStoreDir: custom,
		HomeDir:     root,
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if loc.StoreDir != custom {
		t.Errorf("StoreDir = %q, want %q", loc.StoreDir, custom)
	}
	if !loc.Exists {
		t.Errorf("Exists = false, want true")
	}

	missing := filepath.Join(root, "does-not-exist")
	loc2, err := Resolve(ResolveOptions{
		CWD:         root,
		EnvStoreDir: missing,
		HomeDir:     root,
	})
	if err != nil {
		t.Fatalf("Resolve(missing) error = %v", err)
	}
	if loc2.StoreDir != missing {
		t.Errorf("StoreDir = %q, want %q", loc2.StoreDir, missing)
	}
	if loc2.Exists {
		t.Errorf("Exists = true, want false")
	}
}

func TestResolveWalkUpStopsAtGitRoot(t *testing.T) {
	root := t.TempDir()
	// Parent above git repo has a .promptbook that must NOT be leaked into the repo.
	mustMkdirAll(t, filepath.Join(root, ".promptbook"))
	repo := filepath.Join(root, "repo")
	mustMkdirAll(t, filepath.Join(repo, ".git"))
	nested := filepath.Join(repo, "a", "b")
	mustMkdirAll(t, nested)

	// Case 1: no .promptbook in repo -> stops at git root, does NOT find root/.promptbook.
	loc, err := Resolve(ResolveOptions{CWD: nested, HomeDir: root})
	if err != nil {
		t.Fatalf("Resolve(no repo store) error = %v", err)
	}
	if loc.Exists {
		t.Errorf("Exists = true (StoreDir=%q), want false", loc.StoreDir)
	}
	if loc.GitRoot != repo {
		t.Errorf("GitRoot = %q, want %q", loc.GitRoot, repo)
	}
	if loc.StoreDir != filepath.Join(nested, ".promptbook") {
		t.Errorf("StoreDir = %q, want %q", loc.StoreDir, filepath.Join(nested, ".promptbook"))
	}

	// Case 2: repo/.promptbook exists -> nested dir finds repo/.promptbook.
	repoStore := filepath.Join(repo, ".promptbook")
	mustMkdirAll(t, repoStore)

	loc, err = Resolve(ResolveOptions{CWD: nested, HomeDir: root})
	if err != nil {
		t.Fatalf("Resolve(with repo store) error = %v", err)
	}
	if !loc.Exists {
		t.Fatalf("Exists = false, want true")
	}
	if loc.StoreDir != repoStore {
		t.Errorf("StoreDir = %q, want %q", loc.StoreDir, repoStore)
	}
	if loc.WorkspaceDir != repo {
		t.Errorf("WorkspaceDir = %q, want %q", loc.WorkspaceDir, repo)
	}
	if loc.GitRoot != repo {
		t.Errorf("GitRoot = %q, want %q", loc.GitRoot, repo)
	}
}

func TestResolveMonorepoSubpackage(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	mustMkdirAll(t, filepath.Join(repo, ".git"))
	mustMkdirAll(t, filepath.Join(repo, ".promptbook"))

	webPkg := filepath.Join(repo, "pkg", "web")
	webStore := filepath.Join(webPkg, ".promptbook")
	webSrc := filepath.Join(webPkg, "src")
	mustMkdirAll(t, webStore)
	mustMkdirAll(t, webSrc)

	loc, err := Resolve(ResolveOptions{CWD: webSrc, HomeDir: root})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if !loc.Exists {
		t.Fatalf("Exists = false, want true")
	}
	if loc.StoreDir != webStore {
		t.Errorf("StoreDir = %q, want %q", loc.StoreDir, webStore)
	}
	if loc.WorkspaceDir != webPkg {
		t.Errorf("WorkspaceDir = %q, want %q", loc.WorkspaceDir, webPkg)
	}
	if loc.GitRoot != repo {
		t.Errorf("GitRoot = %q, want %q", loc.GitRoot, repo)
	}
}

func TestResolveDirFlag(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	projStore := filepath.Join(proj, ".promptbook")
	mustMkdirAll(t, projStore)

	loc, err := Resolve(ResolveOptions{
		CWD:     root,
		DirFlag: proj,
		HomeDir: root,
	})
	if err != nil {
		t.Fatalf("Resolve(DirFlag) error = %v", err)
	}
	if !loc.Exists || loc.StoreDir != projStore {
		t.Errorf("got (%q, exists=%v), want (%q, exists=true)", loc.StoreDir, loc.Exists, projStore)
	}
}
