package repos

import (
	"strings"
	"testing"
)

func TestRunsOnWorkersQueuesTheJobs(t *testing.T) {
	doc := "version: 1\nrepos:\n  acme/own: {review: true}\n  acme/far: {review: true, runs_on: workers}\n"
	files, err := Build([]byte(doc), t.TempDir(), Settings{StatePath: "/s/seen.jsonl"})
	if err != nil {
		t.Fatal(err)
	}
	q := string(files[ExecutorFile(QueueExecutor)])
	if !strings.Contains(q, "acme/far") || !strings.Contains(q, "awf_url: "+queueAddress) {
		t.Errorf("queue file lost the repository or its address:\n%s", q)
	}
	if strings.Contains(string(files[FileAwfGh]), "acme/far") || !strings.Contains(string(files[FileAwfGh]), "acme/own") {
		t.Errorf("default file holds the wrong rules:\n%s", files[FileAwfGh])
	}
}

func TestRunsOnRejectsOtherValues(t *testing.T) {
	if _, err := Build([]byte("version: 1\nrepos:\n  acme/x: {review: true, runs_on: both}\n"), t.TempDir(), Settings{StatePath: "/s/s"}); err == nil {
		t.Fatal("runs_on: both must be refused")
	}
}
