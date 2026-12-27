package system

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const defaultDownloadDir = "/tmp/mountd/disk1_part1/Download"

// DirNode represents a directory entry in the download directory tree.
type DirNode struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	RelPath  string    `json:"relPath"`
	Children []DirNode `json:"children,omitempty"`
}

// DiskStats holds filesystem capacity metrics for Transmission's download directory.
type DiskStats struct {
	Path        string  `json:"path"`
	TotalBytes  uint64  `json:"totalBytes"`
	FreeBytes   uint64  `json:"freeBytes"`
	UsedBytes   uint64  `json:"usedBytes"`
	UsedPercent float64 `json:"usedPercent"`
	Error       string  `json:"error,omitempty"`
}

type settingsPartial struct {
	DownloadDir string `json:"download-dir"`
}

// ResolveDownloadDir reads download-dir from Transmission settings.json or falls back to default.
func ResolveDownloadDir(settingsPath string) string {
	data, err := os.ReadFile(settingsPath)
	if err == nil {
		var s settingsPartial
		if json.Unmarshal(data, &s) == nil && s.DownloadDir != "" {
			return s.DownloadDir
		}
	}
	return defaultDownloadDir
}

// GetDiskStats returns filesystem usage for path (walking up to an existing parent if needed).
func GetDiskStats(path string) DiskStats {
	target := path
	for target != "/" && target != "" {
		if _, err := os.Stat(target); err == nil {
			break
		}
		target = filepath.Dir(target)
	}

	var st syscall.Statfs_t
	if err := syscall.Statfs(target, &st); err != nil {
		return DiskStats{Path: path, Error: err.Error()}
	}

	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	free := st.Bavail * bsize
	var used uint64
	if total >= free {
		used = total - free
	}
	var pct float64
	if total > 0 {
		pct = float64(used) / float64(total) * 100
	}

	return DiskStats{
		Path:        path,
		TotalBytes:  total,
		FreeBytes:   free,
		UsedBytes:   used,
		UsedPercent: pct,
	}
}

// Handler serves GET /api/system.
func Handler(settingsPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := ResolveDownloadDir(settingsPath)
		stats := GetDiskStats(dir)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats)
	}
}

// BuildDirTree walks subdirectories under rootPath up to maxDepth, ignoring hidden directories.
func BuildDirTree(rootPath string, maxDepth int) (DirNode, error) {
	cleanRoot := filepath.Clean(rootPath)
	root := DirNode{
		Name:    filepath.Base(cleanRoot),
		Path:    cleanRoot,
		RelPath: "",
	}
	if maxDepth <= 0 {
		return root, nil
	}
	entries, err := os.ReadDir(cleanRoot)
	if err != nil {
		return root, err
	}
	root.Children = readSubdirs(cleanRoot, cleanRoot, entries, 1, maxDepth)
	return root, nil
}

func readSubdirs(rootPath, currentDir string, entries []os.DirEntry, depth, maxDepth int) []DirNode {
	var children []DirNode
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		childPath := filepath.Join(currentDir, name)
		rel, err := filepath.Rel(rootPath, childPath)
		if err != nil {
			rel = name
		}
		node := DirNode{
			Name:    name,
			Path:    childPath,
			RelPath: filepath.ToSlash(rel),
		}
		if depth < maxDepth {
			if subEntries, err := os.ReadDir(childPath); err == nil {
				node.Children = readSubdirs(rootPath, childPath, subEntries, depth+1, maxDepth)
			}
		}
		children = append(children, node)
	}
	sort.Slice(children, func(i, j int) bool {
		return strings.ToLower(children[i].Name) < strings.ToLower(children[j].Name)
	})
	return children
}

func isWithinRoot(root, candidate string) bool {
	cleanRoot := filepath.Clean(root)
	cleanCandidate := filepath.Clean(candidate)
	rel, err := filepath.Rel(cleanRoot, cleanCandidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isValidFolderName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	return filepath.Base(name) == name
}

type directoriesResponse struct {
	Root        DirNode `json:"root"`
	CreatedPath string  `json:"createdPath,omitempty"`
}

type createDirRequest struct {
	ParentPath string `json:"parentPath"`
	Name       string `json:"name"`
}

// DirectoriesHandler serves GET and POST /api/directories.
func DirectoriesHandler(settingsPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root := filepath.Clean(ResolveDownloadDir(settingsPath))

		switch r.Method {
		case http.MethodGet:
			tree, err := BuildDirTree(root, 3)
			if err != nil && !os.IsNotExist(err) {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(directoriesResponse{Root: tree})

		case http.MethodPost:
			var req createDirRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid JSON body", http.StatusBadRequest)
				return
			}
			parent := strings.TrimSpace(req.ParentPath)
			if parent == "" {
				parent = root
			} else {
				parent = filepath.Clean(parent)
			}
			if !isWithinRoot(root, parent) {
				http.Error(w, "parentPath must be inside download directory", http.StatusBadRequest)
				return
			}
			name := strings.TrimSpace(req.Name)
			if !isValidFolderName(name) {
				http.Error(w, "invalid folder name", http.StatusBadRequest)
				return
			}
			target := filepath.Join(parent, name)
			if !isWithinRoot(root, target) {
				http.Error(w, "target path outside download directory", http.StatusBadRequest)
				return
			}
			if err := os.MkdirAll(target, 0775); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			tree, err := BuildDirTree(root, 3)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(directoriesResponse{
				Root:        tree,
				CreatedPath: target,
			})

		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
