package service

import (
	"archive/zip"
	"cmp"
	"fmt"
	"io"
	"strings"
)

// 标题是单个文件名。目录分隔符只来自文档树，导出时补上扩展名。
func DocumentName(name, ext string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if ext != "" && strings.HasSuffix(strings.ToLower(name), ext) {
		name = strings.TrimRight(name[:len(name)-len(ext)], " .")
	}
	return cmp.Or(name, "未命名")
}

func WriteDocumentsZip(dst io.Writer, folders []DocumentFolder, files []DocumentFile) error {
	archive := zip.NewWriter(dst)
	// 同一目录的标题可能重复，或转换成了相同的文件名。按导出顺序编号。
	used := map[string]bool{}
	nextPath := func(parent, name, ext string) string {
		base := parent + DocumentName(name, ext)
		path := base + ext
		for i := 2; used[strings.ToLower(path)]; i++ {
			path = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		used[strings.ToLower(path)] = true
		return path
	}
	byID := make(map[string]DocumentFolder, len(folders))
	for _, folder := range folders {
		byID[folder.ID] = folder
	}
	paths := map[string]string{"": ""}
	var directory func(string) string
	directory = func(id string) string {
		if path, found := paths[id]; found {
			return path
		}
		f := byID[id]
		paths[id] = nextPath(directory(f.ParentID), f.Name, "") + "/"
		return paths[id]
	}
	for _, folder := range folders {
		if _, err := archive.Create(directory(folder.ID)); err != nil {
			return err
		}
	}
	for _, file := range files {
		w, err := archive.Create(nextPath(directory(file.FolderID), file.Title, ".md"))
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, file.Content); err != nil {
			return err
		}
	}
	return archive.Close()
}
