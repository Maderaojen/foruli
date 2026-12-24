package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWordsComeBeforeKinds(t *testing.T) {
	dir := t.TempDir()
	for folder, file := range map[string]string{"three-lab": "package.json", "merge-lab": "package.json", "cube": "package.json", "dice": "package.json", "alone": "go.mod"} {
		must(t, os.Mkdir(filepath.Join(dir, folder), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, folder, file), nil, 0o644))
	}
	got := Suggest(dir, []string{"alone", "cube", "dice", "merge-lab", "three-lab"})
	want := []Proposal{{"lab", true, []string{"merge-lab", "three-lab"}}, {"javascript", false, []string{"cube", "dice"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}
