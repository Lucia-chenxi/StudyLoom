package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Values map[string]string
type Update struct {
	Key   string  `json:"key"`
	Value *string `json:"value"`
}
type Note struct {
	Lesson   string  `json:"lesson"`
	Kind     string  `json:"kind"`
	Text     string  `json:"text"`
	Previous *string `json:"previous"`
}

var stateKey = regexp.MustCompile(`^(last|layout|queue|divider|width-(notes|chat|both)|progress-[0-9]{2,5}|draft-[0-9]{2,5}|question-[0-9]{2,5})$`)

func (s *Library) state(id string) Values {
	v := Values{}
	if dir := s.folder(id, false); dir != "" {
		_ = read(filepath.Join(dir, "state.json"), &v)
	}
	if v == nil {
		v = Values{}
	}
	return v
}
func passes(value string) int {
	var p struct {
		Passes int `json:"passes"`
	}
	json.Unmarshal([]byte(value), &p)
	return p.Passes
}
func (s *Library) update(id string, changes []Update, mobile bool) error {
	if len(changes) > 200 {
		return errors.New("进度数据过多。")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.load(id, false)
	if e != nil {
		return e
	}
	v := s.state(id)
	for _, item := range changes {
		key := item.Key
		if !stateKey.MatchString(key) || mobile && strings.HasPrefix(key, "question-") {
			return errors.New("无法更新这项偏好。")
		}
		if item.Value == nil {
			delete(v, key)
			continue
		}
		if len(*item.Value) > 2<<20 {
			return errors.New("草稿过长，请点击存入课程笔记。")
		}
		if strings.HasPrefix(key, "progress-") {
			if c.lesson(strings.TrimPrefix(key, "progress-")) == nil || !json.Valid([]byte(*item.Value)) {
				return errors.New("学习记录无效。")
			}
			if passes(v[key]) > passes(*item.Value) {
				continue
			}
		}
		v[key] = *item.Value
	}
	return save(filepath.Join(s.folder(id, false), "state.json"), v)
}
func (s *Library) note(id string, n Note, write bool) (*string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.load(id, false)
	if e != nil {
		return nil, e
	}
	l := c.lesson(n.Lesson)
	if l == nil {
		return nil, errors.New("找不到对应的课节。")
	}
	dir := s.folder(id, false)
	file := filepath.Join(dir, "notes", l.Note)
	if n.Kind == "chat" {
		file = filepath.Join(dir, "chat", l.ID+".json")
	}
	var old *string
	info, err := os.Lstat(file)
	if err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("无法打开该文件。")
		}
		raw, e := limitedRead(file, 12<<20)
		if e != nil {
			return nil, e
		}
		text := string(raw)
		old = &text
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if !write {
		return old, nil
	}
	if (old == nil) != (n.Previous == nil) || old != nil && *old != *n.Previous {
		return old, errChanged
	}
	if len(n.Text) > 12<<20 || n.Kind == "chat" && !json.Valid([]byte(n.Text)) {
		return nil, errors.New("记录内容过长或格式无效。")
	}
	if err = writeFile(file, []byte(n.Text)); err != nil {
		return nil, err
	}
	return &n.Text, nil
}
func (s *Library) notesMarkdown(c Course) []byte {
	var buf strings.Builder
	buf.WriteString("# " + c.Title + " · 课程笔记\n")
	for i, l := range c.Lessons {
		text, e := s.note(c.ID, Note{Lesson: l.ID}, false)
		if e == nil && text != nil {
			buf.WriteString("\n## 第 " + strconv.Itoa(i+1) + " 课　" + l.Title + "\n\n" + *text + "\n")
		}
	}
	return []byte(buf.String())
}
func allowedPath(c Course, rel string) bool {
	if !fileID.MatchString(rel) {
		return false
	}
	for _, l := range c.Lessons {
		if l.File == rel {
			return true
		}
	}
	for _, m := range c.Materials {
		if m.File == rel {
			return true
		}
	}
	return false
}
func courseFile(root, rel string) (*os.File, error) {
	if !fileID.MatchString(rel) {
		return nil, errors.New("无效的素材路径。")
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	return r.Open(filepath.FromSlash(rel))
}
func page(portable *Course, theme string, mobile bool) []byte {
	get := func(name string) string { data, _ := bundle.ReadFile(name); return string(data) }
	template := get("web/index.html")
	css := get("web/base.css") + "\n" + get("web/study.css")
	js := get("web/bootstrap.js") + "\n" + get("web/catalog.js") + "\n" + get("web/player.js") + "\n" + get("web/discussion.js") + "\n" + get("web/library.js")
	settings, _ := json.Marshal(map[string]any{"portable": portable, "theme": theme, "mobile": mobile})
	packedIcons := get("web/icons.json")
	lake := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(get("examples/lake.svg")))
	body := strings.NewReplacer("{{CSS}}", css, "{{JS}}", js, "{{SETTINGS}}", string(settings), "{{ICONS}}", packedIcons, "{{BOOK}}", get("web/book.svg"), "{{LAKE}}", lake).Replace(template)
	return []byte(body)
}

// Export a new self-contained page. Do not traverse arbitrary course directories.
func (s *Library) export(c Course, w io.Writer, theme string, includeFiles bool) error {
	root := s.folder(c.ID, false)
	c.Warnings = nil
	c.Lessons = append([]Lesson(nil), c.Lessons...)
	for i := range c.Lessons {
		l := &c.Lessons[i]
		l.Hash = ""
		l.Note = ""
		l.Source = l.Title + ".mp4"
	}
	if !includeFiles {
		c.Materials = nil
	}
	z := zip.NewWriter(w)
	add := func(name string, r io.Reader, compress bool) error {
		method := uint16(zip.Store)
		if compress {
			method = zip.Deflate
		}
		f, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if e != nil {
			return e
		}
		_, e = io.Copy(f, r)
		return e
	}
	if e := add("index.html", bytes.NewReader(page(&c, theme, false)), true); e != nil {
		return e
	}
	copyFile := func(name string) error {
		f, e := courseFile(root, name)
		if e != nil {
			return e
		}
		defer f.Close()
		return add(name, f, false)
	}
	for _, l := range c.Lessons {
		if err := copyFile(l.File); err != nil {
			return err
		}
	}
	for _, m := range c.Materials {
		if err := copyFile(m.File); err != nil {
			return err
		}
	}
	return z.Close()
}
