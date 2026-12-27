package system

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildDirTree(t *testing.T) {
	root := t.TempDir()

	mustMkdir := func(rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, rel), 0775); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}

	mustMkdir("films/Inception")
	mustMkdir("cartoons/Simpsons/Season1")
	mustMkdir("cartoons/Simpsons/Season1/DeepIgnored")
	mustMkdir(".hidden/secret")
	if err := os.WriteFile(filepath.Join(root, "films/readme.txt"), []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}

	tree, err := BuildDirTree(root, 3)
	if err != nil {
		t.Fatalf("BuildDirTree failed: %v", err)
	}

	if tree.Path != filepath.Clean(root) {
		t.Errorf("expected root path %q, got %q", root, tree.Path)
	}
	if len(tree.Children) != 2 {
		t.Fatalf("expected 2 top-level children (cartoons, films), got %d: %+v", len(tree.Children), tree.Children)
	}
	if tree.Children[0].Name != "cartoons" || tree.Children[1].Name != "films" {
		t.Errorf("unexpected child order: %s, %s", tree.Children[0].Name, tree.Children[1].Name)
	}
	if tree.Children[0].RelPath != "cartoons" {
		t.Errorf("expected relPath 'cartoons', got %q", tree.Children[0].RelPath)
	}

	// Depth 2: cartoons/Simpsons
	simpsons := tree.Children[0].Children
	if len(simpsons) != 1 || simpsons[0].Name != "Simpsons" {
		t.Fatalf("expected Simpsons under cartoons, got %+v", simpsons)
	}
	// Depth 3: cartoons/Simpsons/Season1
	seasons := simpsons[0].Children
	if len(seasons) != 1 || seasons[0].Name != "Season1" {
		t.Fatalf("expected Season1 under Simpsons, got %+v", seasons)
	}
	if seasons[0].RelPath != "cartoons/Simpsons/Season1" {
		t.Errorf("unexpected relPath %q", seasons[0].RelPath)
	}
	// Depth 4 should be truncated when maxDepth=3
	if len(seasons[0].Children) != 0 {
		t.Errorf("expected maxDepth=3 to stop at Season1, got children: %+v", seasons[0].Children)
	}
}

func TestDirectoriesHandler(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "films"), 0775); err != nil {
		t.Fatal(err)
	}

	settingsFile := filepath.Join(t.TempDir(), "settings.json")
	settingsData, _ := json.Marshal(map[string]string{"download-dir": root})
	if err := os.WriteFile(settingsFile, settingsData, 0644); err != nil {
		t.Fatal(err)
	}

	handler := DirectoriesHandler(settingsFile)

	// 1. GET /api/directories
	req := httptest.NewRequest(http.MethodGet, "/api/directories", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var getResp directoriesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("unmarshal GET response: %v", err)
	}
	if len(getResp.Root.Children) != 1 || getResp.Root.Children[0].Name != "films" {
		t.Fatalf("unexpected GET tree: %+v", getResp.Root)
	}

	// 2. POST /api/directories - valid subfolder creation
	postBody, _ := json.Marshal(createDirRequest{
		ParentPath: filepath.Join(root, "films"),
		Name:       "SciFi",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/directories", bytes.NewReader(postBody))
	rec = httptest.NewRecorder()
	handler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var postResp directoriesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &postResp); err != nil {
		t.Fatalf("unmarshal POST response: %v", err)
	}
	expectedCreated := filepath.Join(root, "films", "SciFi")
	if postResp.CreatedPath != expectedCreated {
		t.Errorf("expected createdPath %q, got %q", expectedCreated, postResp.CreatedPath)
	}
	if _, err := os.Stat(expectedCreated); err != nil {
		t.Errorf("created directory does not exist on disk: %v", err)
	}

	// 3. POST /api/directories - traversal attempts rejected
	badRequests := []createDirRequest{
		{ParentPath: "/etc", Name: "foo"},
		{ParentPath: filepath.Join(root, ".."), Name: "foo"},
		{ParentPath: root, Name: "../escape"},
		{ParentPath: root, Name: "nested/slash"},
		{ParentPath: root, Name: ".hidden"},
		{ParentPath: root, Name: ""},
	}
	for _, br := range badRequests {
		b, _ := json.Marshal(br)
		r := httptest.NewRequest(http.MethodPost, "/api/directories", bytes.NewReader(b))
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for %+v, got %d", br, w.Code)
		}
	}
}
