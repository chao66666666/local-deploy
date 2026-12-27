// Author: zhangmengchao

package pipeline

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"local-deploy/internal/model"
	"local-deploy/internal/presets"
)

func writeTestFile(t *testing.T, p string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readTarGzNames(t *testing.T, archivePath string) map[string]bool {
	t.Helper()
	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	names := make(map[string]bool)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names[hdr.Name] = true
	}
	return names
}

func TestCollectAndPackageFlatten(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "dist", "index.html"), "<html>new</html>")
	writeTestFile(t, filepath.Join(root, "dist", "static", "app.js"), "console.log(1)")
	writeTestFile(t, filepath.Join(root, "dist", "static", "app.css"), "body{}")

	res, err := CollectAndPackage(context.Background(), root, model.PackageParams{
		Items: []string{"dist"}, Mode: "archive",
	}, "web", func(string) {})
	if err != nil {
		t.Fatalf("CollectAndPackage error: %v", err)
	}
	defer os.RemoveAll(res.TempDir)

	if !res.IsArchive {
		t.Fatalf("expected archive for dist dir")
	}
	names := readTarGzNames(t, res.Path)
	if !names["index.html"] || !names["static/app.js"] || !names["static/app.css"] {
		t.Fatalf("expected flattened entries, got %v", names)
	}
	if names["dist/index.html"] {
		t.Fatalf("should not nest dist/ inside archive: %v", names)
	}
}

func TestPythonExcludes(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.py"), "print('ok')")
	writeTestFile(t, filepath.Join(root, "app", "views.py"), "x=1")
	writeTestFile(t, filepath.Join(root, "venv", "lib", "x.py"), "lib")
	writeTestFile(t, filepath.Join(root, ".venv", "bin", "python"), "bin")
	writeTestFile(t, filepath.Join(root, ".git", "config"), "git")
	writeTestFile(t, filepath.Join(root, "app", "__pycache__", "views.cpython-312.pyc"), "pyc")
	writeTestFile(t, filepath.Join(root, "app", "local.pyc"), "pyc")

	res, err := CollectAndPackage(context.Background(), root, model.PackageParams{
		Items: []string{"."}, Excludes: presets.DefaultPythonExcludes, Mode: "archive",
	}, "py", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(res.TempDir)

	names := readTarGzNames(t, res.Path)
	if !names["main.py"] || !names["app/views.py"] {
		t.Fatalf("expected main.py and app/views.py, got %v", names)
	}
	for forbidden := range names {
		if filepath.IsAbs(forbidden) {
			t.Fatalf("abs path in tar: %s", forbidden)
		}
	}
	for _, bad := range []string{"venv/lib/x.py", ".venv/bin/python", ".git/config", "app/__pycache__/views.cpython-312.pyc", "app/local.pyc"} {
		if names[bad] {
			t.Fatalf("excluded path found in archive: %s", bad)
		}
	}
}

func TestSpringBootAutoSingleJar(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "target", "myapp-1.0.jar"), "JAR_BYTES")
	writeTestFile(t, filepath.Join(root, "target", "original-myapp-1.0.jar"), "ORIGINAL")

	res, err := CollectAndPackage(context.Background(), root, model.PackageParams{
		Items:    []string{"target/*.jar"},
		Excludes: []string{"original-*", "*-sources.jar"},
		Mode:     "auto",
	}, "myapp", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsArchive || res.Name != "myapp-1.0.jar" || res.Path != filepath.Join(root, "target", "myapp-1.0.jar") {
		t.Fatalf("expected direct jar passthrough, got %+v", res)
	}
}

func TestPackageConflictDetection(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "dir1", "app.js"), "1")
	writeTestFile(t, filepath.Join(root, "dir2", "app.js"), "2")

	_, err := CollectAndPackage(context.Background(), root, model.PackageParams{
		Items: []string{"dir1/app.js", "dir2/app.js"}, Mode: "archive",
	}, "x", func(string) {})
	if err == nil {
		t.Fatalf("expected conflict error for duplicate archive names")
	}
}

func TestExpandVarsKeepsBashVariables(t *testing.T) {
	vars := map[string]string{"targetDir": "/opt/app", "target": "/other"}
	out := ExpandVars(`JAR="${targetDir}/${artifactName}"; echo ${HOME} ${target}`, vars)
	// ${targetDir} 应被替换，${HOME} 保留原样，且 ${target} 不干扰 ${targetDir}
	if out != `JAR="/opt/app/${artifactName}"; echo ${HOME} /other` {
		t.Fatalf("unexpected ExpandVars result: %s", out)
	}
}
