package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuideCopiesMatchUseSmithyReferences(t *testing.T) {
	for topic, file := range guideTopics {
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "skills", "use-smithy", "references", file))
		if err != nil {
			t.Fatal(err)
		}
		got, err := guideFS.ReadFile("guide/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("guide %s: apps/cli/cmd/smithy/guide/%s differs from skills/use-smithy/references/%s; copy it over", topic, file, file)
		}
	}
}

func TestGuidePrintsEachTopic(t *testing.T) {
	repo, env := sandbox(t)
	for topic, file := range guideTopics {
		want, _ := guideFS.ReadFile("guide/" + file)
		out, errOut, code := run(t, repo, env, "guide", topic)
		if code != 0 || out != string(want) {
			t.Errorf("guide %s: code %d, stderr %q, output matches: %v", topic, code, errOut, out == string(want))
		}
	}
	out, _, code := run(t, repo, env, "guide", "DELEGATE")
	if code != 0 || !strings.HasPrefix(out, "# Delegate") {
		t.Errorf("guide DELEGATE: code %d, out %.40q", code, out)
	}
}

func TestGuideListsTopicsAndRejectsUnknown(t *testing.T) {
	repo, env := sandbox(t)
	out, _, code := run(t, repo, env, "guide")
	if code != 0 || !strings.Contains(out, "delegate") || !strings.Contains(out, "settings") {
		t.Errorf("guide: code %d, out %q", code, out)
	}
	_, errOut, code := run(t, repo, env, "guide", "nope")
	if code != 2 || !strings.Contains(errOut, "delegate") {
		t.Errorf("guide nope: code %d, stderr %q", code, errOut)
	}
}
