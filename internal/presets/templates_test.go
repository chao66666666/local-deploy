// Author: zhangmengchao

package presets

import (
	"strings"
	"testing"

	"local-deploy/internal/model"
)

func TestPresetsStructure(t *testing.T) {
	cases := []struct {
		id       string
		minSteps int
	}{
		{PresetSpringBoot, 5},
		{PresetWebDist, 4},
		{PresetWebHTML, 3},
		{PresetPython, 4},
		{PresetCustom, 0},
	}
	for _, tc := range cases {
		steps := BuildSteps(tc.id, model.PresetInput{})
		if tc.minSteps == 0 {
			if len(steps) != 0 {
				t.Fatalf("custom preset should return empty list")
			}
			continue
		}
		if len(steps) < tc.minSteps {
			t.Fatalf("preset %s: expected at least %d steps, got %d", tc.id, tc.minSteps, len(steps))
		}
		for _, s := range steps {
			if s.ID == "" || s.Type == "" || s.Group == "" {
				t.Fatalf("preset %s has step missing required fields: %+v", tc.id, s)
			}
		}
	}
}

func TestSpringBootScriptContainsVariables(t *testing.T) {
	script := BuildSpringBootScript("-Xmx2g", "prod", "--server.port=8081")
	if !strings.Contains(script, `JVM_OPTS="-Xmx2g"`) || !strings.Contains(script, `--spring.profiles.active=prod --server.port=8081`) {
		t.Fatalf("script options not rendered properly:\n%s", script)
	}
	if !strings.Contains(script, `${targetDir}`) || !strings.Contains(script, `${logFile}`) {
		t.Fatalf("script must keep template variables: \n%s", script)
	}
}

func TestPythonCleanTargetDefaultFalse(t *testing.T) {
	steps := BuildSteps(PresetPython, model.PresetInput{})
	for _, s := range steps {
		if s.Type == "upload" {
			if s.Upload.CleanTarget {
				t.Fatalf("python upload must default cleanTarget=false to protect online venv")
			}
		}
	}
}
