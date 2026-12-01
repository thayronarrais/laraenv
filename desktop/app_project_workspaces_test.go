package main

import (
	"slices"
	"testing"
)

func TestWorkspaceVisibleToProjectListAndClearedOnRemoval(t *testing.T) {
	app, _ := projectScriptsApp(t, "")
	if err := app.cfg.SetProjectTags("demo", []string{"client"}); err != nil {
		t.Fatal(err)
	}
	state, err := app.CreateProjectWorkspace("Design")
	if err != nil {
		t.Fatal(err)
	}
	id := state.Groups[0].ID
	for _, invalid := range []string{"unknown", "DEMO", "../demo"} {
		if _, err := app.AssignProjectWorkspace(invalid, id); err == nil {
			t.Fatalf("invalid project %q should not be assigned", invalid)
		}
	}
	if _, err := app.AssignProjectWorkspace("demo", id); err != nil {
		t.Fatal(err)
	}
	items, err := app.ListProjects()
	if err != nil || len(items) != 1 || items[0].WorkspaceName != "Design" || !slices.Equal(items[0].Tags, []string{"client"}) {
		t.Fatalf("project list = %+v, err = %v", items, err)
	}
	if err := app.forgetProjectWorkspace("demo"); err != nil {
		t.Fatal(err)
	}
	if got := app.GetProjectWorkspaces(); len(got.Assignments) != 0 || len(got.Groups) != 1 {
		t.Fatalf("cleanup = %+v", got)
	}
}
