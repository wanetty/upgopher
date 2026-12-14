package templates

import (
	"encoding/base64"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// CreateEncodedPath creates a base64-encoded path combining current path and file name
func CreateEncodedPath(currentPath string, fileName string) string {
	decodedFilePath, _ := base64.StdEncoding.DecodeString(currentPath)
	return base64.StdEncoding.EncodeToString([]byte(filepath.Join(string(decodedFilePath), fileName)))
}

// IsTextFile determines if a file can be read as text based on its extension
func IsTextFile(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	// List of file extensions considered readable as text
	textExtensions := map[string]bool{
		".txt": true, ".md": true, ".json": true, ".xml": true, ".html": true, ".css": true,
		".js": true, ".go": true, ".py": true, ".java": true, ".c": true, ".cpp": true,
		".h": true, ".swift": true, ".rb": true, ".php": true, ".sh": true, ".bat": true,
		".log": true, ".csv": true, ".yml": true, ".yaml": true, ".toml": true, ".ini": true,
		".cfg": true, ".conf": true, ".properties": true, ".env": true, ".sql": true,
		".ps1": true, ".psm1": true, ".psd1": true,
	}
	return textExtensions[ext]
}

// CreateFolderRow generates a navigable folder with contextual actions.
func CreateFolderRow(file fs.DirEntry, currentPath string, fileInfo os.FileInfo, readOnly bool) string {
	return itemRow(CreateEncodedPath(currentPath, file.Name()), fileInfo, readOnly, "-", "-")
}

// CreateFileRow generates a file with a direct download control.
func CreateFileRow(file fs.DirEntry, currentPath string, fileInfo os.FileInfo, customPaths map[string]string, readOnly bool, formatFileSize func(int64) (float64, string)) string {
	parent, _ := base64.StdEncoding.DecodeString(currentPath)
	alias := customPaths[filepath.Join(string(parent), file.Name())]
	if alias == "" {
		alias = "-"
	}
	size, unit := formatFileSize(fileInfo.Size())
	display := fmt.Sprintf("%.2f %s", size, strings.Replace(unit, "Bytes", "B", 1))
	if unit == "bytes" {
		display = fmt.Sprintf("%d B", fileInfo.Size())
	}
	return itemRow(CreateEncodedPath(currentPath, file.Name()), fileInfo, readOnly, display, html.EscapeString(alias))
}

func itemRow(path string, info os.FileInfo, readOnly bool, size, alias string) string {
	name := html.EscapeString(info.Name())
	kind, meta := "file", size
	label := `<button class="item-name" data-action="open"><i class="icon icon-file-o"></i><span>` + name + `</span></button>`
	download := `<button data-action="download" title="Download" aria-label="Download ` + name + `"><i class="icon icon-download"></i></button>`
	if info.IsDir() {
		kind, meta = "folder", "Folder"
		label = `<a class="item-name" href="/?path=` + url.QueryEscape(path) + `"><i class="icon icon-folder"></i><span>` + name + `</span></a>`
		download = ""
	}
	return fmt.Sprintf(`<tr data-kind="%s" data-name="%s" data-writable="%t" data-preview="%t" data-bytes="%d">
        <td class="col-checkbox"><label><input type="checkbox" class="file-select-checkbox" aria-label="Select %s" data-path="%s"></label></td>
        <td>%s<small>%s · %s</small></td>
        <td>%s</td><td>%s</td><td>%s</td><td>%s</td>
        <td><div class="row-tools">%s<button data-action="more" aria-label="Actions for %s" title="More actions" aria-haspopup="dialog"><i class="icon icon-more"></i></button></div></td>
    </tr>`, kind, name, !readOnly, !info.IsDir() && IsTextFile(info.Name()), info.Size(), name, path, label, meta, info.ModTime().Format("02 Jan 2006"), info.Mode(), size, info.ModTime().Format("2006-01-02 15:04"), alias, download, name)
}

// CreateZipButton generates HTML for the zip download button
func CreateZipButton(currentPath string) string {
	target := "/zip"
	if currentPath != "" {
		target += "?path=" + url.QueryEscape(currentPath)
	}
	return `<button class="secondary" aria-label="Download folder as ZIP" title="Download folder as ZIP" onclick="downloadFile('` + target + `')"><i class="icon icon-download"></i><span>Download ZIP</span></button>`
}
