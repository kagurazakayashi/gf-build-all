package build

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/ini"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

func mustIni(t *testing.T, path string) *ini.File {
	t.Helper()
	cfg, err := ini.Parse(path)
	if err != nil {
		t.Fatalf("ini.Parse 失敗：%v", err)
	}
	return cfg
}

func TestBackendReleaseName(t *testing.T) {
	t.Run("build.ini 優先", func(t *testing.T) {
		_, p := newFixture(t)
		cfg := mustIni(t, p.Backend.BuildINI)
		if got := BackendReleaseName(p.Backend, cfg); got != "custom-exe" {
			t.Errorf("BackendReleaseName = %q，期待 custom-exe", got)
		}
	})

	t.Run("ini 名稱為空時取 module 末段", func(t *testing.T) {
		root := t.TempDir()
		writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/modapp\n")
		writeFixtureFile(t, filepath.Join(root, "build.ini"), "[project]\nname =\n")
		p, err := project.Detect(root)
		if err != nil {
			t.Fatalf("Detect 失敗：%v", err)
		}
		cfg := mustIni(t, p.Backend.BuildINI)
		if got := BackendReleaseName(p.Backend, cfg); got != "modapp" {
			t.Errorf("BackendReleaseName = %q，期待 modapp", got)
		}
	})

	t.Run("nil ini 與 nil backend", func(t *testing.T) {
		if got := BackendReleaseName(nil, nil); got != "" {
			t.Errorf("BackendReleaseName(nil,nil) = %q，期待空字串", got)
		}
	})
}

func TestBackendDebugExeName(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module github.com/example/tongdy_backend_single\n")
	p, err := project.Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	want := "tongdy_backend_single_build"
	if got := BackendDebugExeName(p.Backend); got != want {
		t.Errorf("BackendDebugExeName = %q，期待 %q", got, want)
	}
	if got := BackendDebugExeName(nil); got != "" {
		t.Errorf("nil backend 應回傳空字串，得到 %q", got)
	}
}

func TestBackendVersion(t *testing.T) {
	_, p := newFixture(t)
	cfg := mustIni(t, p.Backend.BuildINI)
	if got := BackendVersion(cfg); got != "3.9.0" {
		t.Errorf("BackendVersion = %q，期待 3.9.0", got)
	}
	if got := BackendVersion(nil); got != "" {
		t.Errorf("nil ini 應回傳空字串，得到 %q", got)
	}
}

func TestFrontendBinDir(t *testing.T) {
	cases := []struct {
		name     string
		binDir   string
		name0    string
		ver      string
		platform string
		want     string
	}{
		{"bin", "bin", "MyTongdy", "1.0.0", "web", filepath.Join("bin", "MyTongdy_v1.0.0_web")},
		{"no version", "bin", "MyTongdy", "", "web", filepath.Join("bin", "MyTongdy_web")},
		{"no name", "bin", "", "", "web", filepath.Join("bin", "_web")},
		{"trim", "bin", " MyTongdy ", " 1.0.0 ", " web ", filepath.Join("bin", "MyTongdy_v1.0.0_web")},
	}
	for _, cse := range cases {
		t.Run(cse.name, func(t *testing.T) {
			if got := FrontendBinDir(cse.binDir, cse.name0, cse.ver, cse.platform); got != cse.want {
				t.Errorf("FrontendBinDir = %q，期待 %q", got, cse.want)
			}
		})
	}
}

func TestExeExt(t *testing.T) {
	want := ""
	if runtime.GOOS == "windows" {
		want = ".exe"
	}
	if got := ExeExt(); got != want {
		t.Errorf("ExeExt = %q，期待 %q（GOOS=%s）", got, want, runtime.GOOS)
	}
}

func TestModuleLastSegment(t *testing.T) {
	cases := map[string]string{
		"github.com/example/app": "app",
		"example.com/app/":       "app",
		"single":                 "single",
		"":                       "",
	}
	for module, want := range cases {
		if got := moduleLastSegment(module); got != want {
			t.Errorf("moduleLastSegment(%q) = %q，期待 %q", module, got, want)
		}
	}
}
