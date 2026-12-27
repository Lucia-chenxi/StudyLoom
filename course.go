package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Lesson struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Topic    string  `json:"topic"`
	Source   string  `json:"source"`
	File     string  `json:"file"`
	Note     string  `json:"note,omitempty"`
	Duration float64 `json:"duration"`
	Evidence string  `json:"evidence"`
	Summary  string  `json:"summary,omitempty"`
	Hash     string  `json:"hash,omitempty"`
}
type Guide struct {
	Prep     string `json:"prep"`
	Question string `json:"question"`
	Test     string `json:"test"`
}
type Material struct {
	Name string `json:"name"`
	File string `json:"file"`
	Size int64  `json:"size"`
}
type Part struct {
	ID   string  `json:"id"`
	From float64 `json:"from"`
	To   float64 `json:"to"`
}
type Day struct {
	Parts   []Part `json:"parts"`
	Minutes int    `json:"minutes"`
}
type Course struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Goal      string           `json:"goal"`
	Level     string           `json:"level"`
	Daily     int              `json:"daily"`
	Rate      float64          `json:"rate"`
	Review    int              `json:"review"`
	Lessons   []Lesson         `json:"lessons"`
	Guides    map[string]Guide `json:"guides,omitempty"`
	Materials []Material       `json:"materials,omitempty"`
	Warnings  []string         `json:"warnings,omitempty"`
	Schedule  []Day            `json:"schedule"`
	Created   int64            `json:"created"`
	Rev       int              `json:"rev"`
	Bytes     int64            `json:"bytes"`
	Cover     string           `json:"cover,omitempty"`
	Demo      bool             `json:"demo,omitempty"`
}
type Library struct {
	root string
	mu   sync.Mutex
}

var idRE = regexp.MustCompile("^[a-f0-9]{16}$")
var lessonRE = regexp.MustCompile("^[0-9]{2,5}$")
var fileID = regexp.MustCompile(`^(media|materials)/[0-9]{2,6}\.[a-z0-9]+$`)
var errChanged = errors.New("文件已在其他地方更新，请重新打开后核对。")

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func home() string {
	if p := os.Getenv("STUDYLOOM_HOME"); p != "" {
		a, _ := filepath.Abs(p)
		return a
	}
	user, err := os.UserConfigDir()
	if err != nil {
		panic("找不到用户资料目录")
	}
	return filepath.Join(user, "StudyLoom")
}
func openLibrary(root string) (*Library, error) {
	l := &Library{root: root}
	for _, dir := range []string{"courses", "drafts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			return nil, err
		}
	}
	return l, nil
}
func (s *Library) folder(id string, draft bool) string {
	if !idRE.MatchString(id) {
		return ""
	}
	group := "courses"
	if draft {
		group = "drafts"
	}
	return filepath.Join(s.root, group, id)
}
func writeFile(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".writing-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func save(path string, value any) error {
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		return e
	}
	return writeFile(path, append(b, '\n'))
}
func read(path string, value any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, value)
}
func label(t string, n int) string {
	s := strings.Join(strings.Fields(t), " ")
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}
func safeName(n string) string {
	n = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1F]`).ReplaceAllString(n, " ")
	return strings.Trim(label(n, 62), ". ")
}
func (c *Course) lesson(id string) *Lesson {
	for i := range c.Lessons {
		if c.Lessons[i].ID == id {
			return &c.Lessons[i]
		}
	}
	return nil
}
func (c *Course) validate() error {
	if c.Title == "" || !idRE.MatchString(c.ID) || len(c.Lessons) == 0 || len(c.Lessons) > 5000 {
		return errors.New("请填写课程名并至少添加一个可播放的视频。")
	}
	if c.Daily < 5 || c.Daily > 720 || c.Review < 0 || c.Review >= c.Daily ||
		!slices.Contains([]float64{1, 1.5, 2}, c.Rate) {
		return errors.New("请检查每日时长、预习自测时间和倍速。")
	}
	seen := map[string]bool{}
	for _, l := range c.Lessons {
		if seen[l.ID] || !lessonRE.MatchString(l.ID) || l.Title == "" || l.Topic == "" || l.Duration <= 0 || l.Duration > 86400 ||
			!fileID.MatchString(l.File) || !strings.HasPrefix(l.File, "media/") ||
			l.Note == "" || filepath.Base(l.Note) != l.Note || strings.ContainsAny(l.Note, `/\:`) || !strings.HasSuffix(l.Note, ".md") {
			return errors.New("课程中的课号、时长或名称无效。")
		}
		seen[l.ID] = true
	}
	for _, m := range c.Materials {
		if !fileID.MatchString(m.File) || !strings.HasPrefix(m.File, "materials/") {
			return errors.New("资料路径无效。")
		}
	}
	return nil
}

// Leave short lessons intact. An oversized lesson has explicit source-time ranges.
func schedule(lessons []Lesson, daily, review int, rate float64) []Day {
	budget := float64(daily-review) * 60 * rate
	days := []Day{}
	current := Day{}
	used := 0.0
	if budget <= 0 {
		return nil
	}
	flush := func() {
		if len(current.Parts) > 0 {
			current.Minutes = review + int(math.Ceil(used/rate/60-1e-9))
			days = append(days, current)
			current = Day{}
			used = 0
		}
	}
	for _, l := range lessons {
		if used+l.Duration > budget {
			flush()
		}
		for start := 0.0; start < l.Duration; {
			end := min(start+budget, l.Duration)
			current.Parts = append(current.Parts, Part{l.ID, start, end})
			used += end - start
			if used >= budget {
				flush()
			}
			start = end
		}
	}
	flush()
	return days
}
func (s *Library) load(id string, draft bool) (Course, error) {
	var c Course
	dir := s.folder(id, draft)
	if dir == "" {
		return c, errors.New("课程编号无效。")
	}
	if e := read(filepath.Join(dir, "course.json"), &c); e != nil || c.ID != id {
		return c, errors.New("找不到这门课，请返回课程库。")
	}
	return c, c.validate()
}
func (s *Library) store(c *Course, draft bool) error {
	if err := c.validate(); err != nil {
		return err
	}
	c.Schedule = schedule(c.Lessons, c.Daily, c.Review, c.Rate)
	c.Rev++
	return save(filepath.Join(s.folder(c.ID, draft), "course.json"), c)
}
func (s *Library) list(draft bool) []Course {
	group := "courses"
	if draft {
		group = "drafts"
	}
	entries, _ := os.ReadDir(filepath.Join(s.root, group))
	result := []Course{}
	for _, entry := range entries {
		if !entry.IsDir() || !idRE.MatchString(entry.Name()) {
			continue
		}
		c, err := s.load(entry.Name(), draft)
		if err == nil {
			result = append(result, c)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Created > result[j].Created })
	return result
}

func sameSchedule(before, after Course) bool {
	if before.Daily != after.Daily || before.Review != after.Review || before.Rate != after.Rate || len(before.Lessons) != len(after.Lessons) || len(before.Schedule) == 0 {
		return false
	}
	for i, l := range after.Lessons {
		if l.ID != before.Lessons[i].ID || l.Duration != before.Lessons[i].Duration {
			return false
		}
	}
	return true
}

func (s *Library) keepDraft(p Course) (Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, e := s.load(p.ID, true)
	if e != nil {
		return current, e
	}
	if p.Rev != current.Rev {
		return current, errChanged
	}
	changed, e := edit(current, p)
	if e != nil {
		return current, e
	}
	e = s.store(&changed, true)
	return changed, e
}

// Only editable fields are accepted. A plan can never pick a note, video or file path.
func edit(c Course, update Course) (Course, error) {
	c.Title = label(update.Title, 80)
	c.Goal = label(update.Goal, 240)
	c.Level = label(update.Level, 30)
	c.Rate = update.Rate
	c.Daily = update.Daily
	c.Review = update.Review
	if len(update.Lessons) != len(c.Lessons) {
		return c, errors.New("每节课需要且只能出现一次。")
	}
	out := []Lesson{}
	for _, entry := range update.Lessons {
		existing := c.lesson(entry.ID)
		if existing == nil {
			return c, errors.New("课程编号不匹配。")
		}
		lesson := *existing
		lesson.Title = label(entry.Title, 120)
		lesson.Topic = label(entry.Topic, 64)
		lesson.Summary = label(entry.Summary, 350)
		out = append(out, lesson)
	}
	c.Lessons = out
	if update.Guides != nil {
		c.Guides = map[string]Guide{}
		for t, g := range update.Guides {
			c.Guides[label(t, 64)] = Guide{label(g.Prep, 200), label(g.Question, 200), label(g.Test, 200)}
		}
	}
	return c, c.validate()
}
func (s *Library) commit(p Course, draft bool) (Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, e := s.load(p.ID, draft)
	if e != nil {
		return current, e
	}
	if p.Rev != current.Rev {
		return current, errChanged
	}
	c, e := edit(current, p)
	if e != nil {
		return c, e
	}
	if draft {
		c.Created = time.Now().UnixMilli()
		for i := range c.Lessons {
			l := &c.Lessons[i]
			l.Note = fmt.Sprintf("第%02d课 %s.md", i+1, safeName(l.Title))
		}
	}
	if !draft && sameSchedule(current, c) {
		c.Rev++
		return c, save(filepath.Join(s.folder(c.ID, false), "course.json"), c)
	}
	if e = s.store(&c, draft); e != nil {
		return c, e
	}
	if draft {
		e = os.Rename(s.folder(c.ID, true), s.folder(c.ID, false))
	}
	return c, e
}
func (s *Library) discard(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.load(id, true); err != nil {
		return err
	}
	return os.RemoveAll(s.folder(id, true))
}
