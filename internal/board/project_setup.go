package board

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

var ErrProjectConflict = errors.New("项目名称或目录已被占用")

type DirectoryList struct {
	Path        string   `json:"path"`
	Parent      string   `json:"parent"`
	Directories []string `json:"directories"`
}

func (b *Board) projectPath(path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(b.settings.Load().ProjectsDir, path)
	}
	return filepath.Clean(path)
}

func (b *Board) ProjectDirectories(path string) (DirectoryList, error) {
	dir := b.projectPath(path)
	// 尚未创建过项目时，从离默认位置最近的已有目录开始浏览。
	if path == "" {
		for {
			_, err := os.Stat(dir)
			if !errors.Is(err, os.ErrNotExist) || filepath.Dir(dir) == dir {
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	result := DirectoryList{Path: dir, Parent: filepath.Dir(dir), Directories: []string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return result, fmt.Errorf("无法浏览目录 %s，请检查路径和读取权限", dir)
	}
	for _, entry := range entries {
		child := filepath.Join(dir, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			info, err := os.Stat(child)
			if err != nil || !info.IsDir() {
				continue
			}
		} else if !entry.IsDir() {
			continue
		}
		result.Directories = append(result.Directories, child)
	}
	return result, nil
}

type ProjectPreview struct {
	Mode       string `json:"mode"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Adjusted   bool   `json:"adjusted,omitzero"`
	Conflict   string `json:"conflict,omitempty"`
	ExistingID string `json:"existingId,omitempty"`
}

type projectIndex struct {
	names map[string]bool
	paths map[string]string
}

// 新建目录按预留的路径查重。已有目录还要识别符号链接、大小写别名等。
func (index projectIndex) lookup(path string) (string, bool) {
	if id, ok := index.paths[path]; ok {
		return id, true
	}
	if info, err := os.Stat(path); err == nil {
		for other, id := range index.paths {
			if existing, err := os.Stat(other); err == nil && os.SameFile(info, existing) {
				return id, true
			}
		}
	}
	return "", false
}

// 调用方持有 b.mu，克隆中的目录还没有项目 ID。
func (b *Board) projectLocations(q queryer, except string) (projectIndex, error) {
	index := projectIndex{names: map[string]bool{}, paths: map[string]string{}}
	for path, name := range b.creatingProjects {
		index.names[strings.ToLower(name)] = true
		index.paths[path] = ""
	}
	rows, err := q.Query("SELECT id,name,path FROM projects WHERE id<>?", except)
	if err != nil {
		return index, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, path string
		if err := rows.Scan(&id, &name, &path); err != nil {
			return index, err
		}
		index.names[strings.ToLower(name)] = true
		index.paths[path] = id
	}
	return index, rows.Err()
}

func (b *Board) checkProjectLocation(q queryer, before, next Project) error {
	if before.Name == next.Name && before.Path == next.Path {
		return nil
	}
	index, err := b.projectLocations(q, before.ID)
	if err != nil {
		return err
	}
	if before.Name != next.Name && index.names[strings.ToLower(next.Name)] {
		return ErrProjectConflict
	}
	if before.Path != next.Path {
		if _, taken := index.lookup(next.Path); taken {
			return ErrProjectConflict
		}
	}
	return nil
}

func repositoryName(repository string) (string, error) {
	invalid := errors.New("请填写 HTTP(S)、SSH 仓库地址或服务端本地仓库的绝对路径")
	credentials := errors.New("请移除仓库地址中的凭据、参数或片段，私有仓库请配置服务端 Git 凭据")
	path := repository
	if !filepath.IsAbs(repository) {
		if strings.ContainsAny(repository, "?#") {
			return "", credentials
		}
		if strings.Contains(repository, "://") {
			u, err := url.Parse(repository)
			if err != nil || u.Path == "" || (u.Scheme != "file" && u.Hostname() == "") {
				return "", invalid
			}
			if u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh" && u.Scheme != "file" {
				return "", invalid
			}
			if u.User != nil {
				if _, password := u.User.Password(); password || u.Scheme != "ssh" {
					return "", credentials
				}
			}
			path = u.Path
		} else {
			// SSH 的简写形式，例如 git@example.com:team/orders.git。
			host, repo, ok := strings.Cut(repository, ":")
			if !ok || host == "" || strings.ContainsAny(host, "/\\ ") || strings.HasPrefix(repo, ":") || strings.Contains(repo, "@") {
				return "", invalid
			}
			path = repo
		}
	}
	path = strings.TrimSuffix(strings.TrimRight(filepath.ToSlash(path), "/"), "/.git")
	name := path[strings.LastIndexByte(path, '/')+1:]
	return strings.TrimSuffix(name, ".git"), nil
}

func (b *Board) PreviewProject(input object) (ProjectPreview, error) {
	return b.planProject(input, false, "")
}

func (b *Board) planProject(input object, reserve bool, defaultName string) (ProjectPreview, error) {
	name := strings.TrimSpace(bp.Text(input["name"]))
	path := strings.TrimSpace(bp.Text(input["path"]))
	mode := bp.Text(input["mode"])
	if mode == "" {
		// 兼容原来传入 name + path 或 managed 的调用。
		mode = "blank"
		if path != "" && input["managed"] != true {
			mode = "existing"
		}
	}
	preview := ProjectPreview{Mode: mode}
	base := cmp.Or(name, defaultName)
	switch mode {
	case "existing":
		dir, err := b.projectDir(path)
		if err != nil {
			return preview, err
		}
		path = dir
		base = cmp.Or(base, filepath.Base(dir))
	case "clone":
		repository := strings.TrimSpace(bp.Text(input["repository"]))
		if repository == "" {
			return preview, errors.New("请填写 Git 仓库地址")
		}
		repoName, err := repositoryName(repository)
		if err != nil {
			return preview, err
		}
		base = cmp.Or(name, repoName)
	case "blank":
	default:
		return preview, errors.New("请选择项目创建方式")
	}
	if base == "" {
		return preview, errors.New("请填写项目名称")
	}
	parent := b.projectPath(bp.Text(input["parent"]))
	if path != "" {
		path = b.projectPath(path)
	} else if !filepath.IsLocal(base) || strings.ContainsAny(base, `/\`) || base == "." {
		return preview, errors.New("项目名称无法用作文件夹名，请另填目标目录")
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	index, err := b.projectLocations(b.db, "")
	if err != nil {
		return preview, err
	}
	preview.Name = base
	preview.Path = cmp.Or(path, filepath.Join(parent, base))
	if mode == "existing" {
		if id, taken := index.lookup(path); taken {
			if id == "" {
				return preview, fmt.Errorf("%w，该目录正在创建项目，请稍后再打开", ErrProjectConflict)
			}
			preview.ExistingID = id
			preview.Conflict = "此目录已关联项目"
			return preview, nil
		}
	}

	// 仓库名和默认目录一起编号。自定义的名称和路径独立处理，冲突时先给出建议。
	originalPath := preview.Path
	pair := path == "" && (name == "" || index.names[strings.ToLower(base)])
	for n := 2; ; n++ {
		nameTaken := index.names[strings.ToLower(preview.Name)]
		pathTaken := false
		if mode != "existing" {
			_, err := os.Lstat(preview.Path)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return preview, fmt.Errorf("无法检查目标目录 %s，请检查路径和权限", preview.Path)
			}
			_, registered := index.paths[preview.Path]
			pathTaken = err == nil || registered
		}
		if !nameTaken && !pathTaken {
			if reserve && preview.Conflict == "" {
				b.creatingProjects[preview.Path] = preview.Name
			}
			return preview, nil
		}
		if !preview.Adjusted {
			switch {
			case nameTaken && name != "" && pathTaken && path != "":
				preview.Conflict = "项目名称和目标目录均已被占用"
			case nameTaken && name != "":
				preview.Conflict = "项目名称已被使用"
			case pathTaken && path != "":
				preview.Conflict = "目标目录已被占用"
			}
		}
		preview.Adjusted = true
		suffix := fmt.Sprintf("-%d", n)
		if nameTaken || pair {
			preview.Name = base + suffix
		}
		if pathTaken || path == "" {
			preview.Path = originalPath + suffix
		}
	}
}

func (b *Board) CreateProject(ctx context.Context, input object) (Project, error) {
	return b.createProject(ctx, input, nil)
}

func (b *Board) createProject(ctx context.Context, input object, backup *ProjectBackup) (Project, error) {
	var defaultName string
	if backup != nil {
		defaultName = strings.TrimSpace(backup.Project.Name)
	}
	plan, err := b.planProject(input, true, defaultName)
	if err != nil {
		return Project{}, err
	}
	if plan.ExistingID != "" {
		return Project{}, fmt.Errorf("%w，此目录已关联项目，请直接打开", ErrProjectConflict)
	}
	if plan.Conflict != "" {
		return Project{}, fmt.Errorf("%w，建议使用「%s」和目录 %s", ErrProjectConflict, plan.Name, plan.Path)
	}
	defer func() {
		b.mu.Lock()
		delete(b.creatingProjects, plan.Path)
		b.mu.Unlock()
	}()
	p := Project{Name: plan.Name, Path: plan.Path}
	if err := b.applyProjectOptions(b.db, &p, input, backup != nil); err != nil {
		return Project{}, err
	}
	if plan.Mode != "existing" {
		if err := os.MkdirAll(filepath.Dir(plan.Path), 0755); err != nil {
			return Project{}, fmt.Errorf("无法创建上级目录 %w", err)
		}
		// 只使用本次创建的目录。即使是磁盘上的空目录，也不在其中初始化或克隆。
		if err := os.Mkdir(plan.Path, 0755); err != nil {
			if errors.Is(err, os.ErrExist) {
				return Project{}, ErrProjectConflict
			}
			return Project{}, fmt.Errorf("无法创建项目目录 %w", err)
		}
		if plan.Mode == "clone" {
			args := []string{"clone", "--quiet"}
			if branch := strings.TrimSpace(bp.Text(input["branch"])); branch != "" {
				args = append(args, "--branch", branch)
			}
			args = append(args, "--", strings.TrimSpace(bp.Text(input["repository"])), ".")
			_, err = git(ctx, plan.Path, "", args...)
		} else if input["initGit"] == true {
			_, err = git(ctx, plan.Path, "", "init", "--quiet")
		}
		if err != nil {
			// 此处只清理本次独占创建、尚未完成初始化的目录。
			if cleanupErr := os.RemoveAll(plan.Path); cleanupErr != nil {
				return Project{}, fmt.Errorf("%w。无法清理未完成的目录 %s，%v", err, plan.Path, cleanupErr)
			}
			if errors.Is(err, exec.ErrNotFound) {
				return Project{}, errors.New("服务端找不到 Git，请先安装 Git 后重试")
			}
			if plan.Mode == "clone" {
				return Project{}, fmt.Errorf("克隆失败，请检查仓库地址、分支和服务端 Git 凭据。%w", err)
			}
			return Project{}, err
		}
	}
	// Git 在事务外执行，克隆期间其他项目仍能读写看板。
	err = b.update(func(tx *sql.Tx) error {
		if backup != nil {
			p.ID = uid()
			if err := writeProject(tx, p); err != nil {
				return err
			}
			return backup.restore(tx, p)
		}
		var err error
		p, err = b.insertProject(tx, p)
		return err
	})
	if err != nil && plan.Mode != "existing" {
		os.Remove(plan.Path)
	}
	return p, err
}
