package feature

import (
	"net/http"
	"testing"
)

const testTemplateID = "7bf633a9-a640-63b5-d7c3-de598f1353eb"

func templateSnapshotEnv(t *testing.T) *snapshotEnv {
	t.Helper()
	env := newSnapshotEnv(t)
	env.feature.newID = func() string { return "template-session" }
	env.api.serve(t, http.MethodGet,
		testChastiSafeBaseURL+"/getlockforedit/"+testTemplateID,
		http.StatusOK, "chastisafe/template_edit.json")
	return env
}

func TestSnapshotTemplateCreate(t *testing.T) {
	env := templateSnapshotEnv(t)
	env.snapshot(t, "template_create", "template_create", env.feature.handleTemplateCommand)
}

func TestSnapshotTemplateEdit(t *testing.T) {
	env := templateSnapshotEnv(t)
	env.snapshot(t, "template_edit", "template_edit", env.feature.handleTemplateCommand)
}

func TestSnapshotTemplateView(t *testing.T) {
	env := templateSnapshotEnv(t)
	env.snapshot(t, "template_view", "template_view", env.feature.handleTemplateCommand)
}

func TestSnapshotTemplateDelete(t *testing.T) {
	env := templateSnapshotEnv(t)
	env.snapshot(t, "template_delete", "template_delete", env.feature.handleTemplateCommand)
}
