package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

type Job struct {
	ID      string  `json:"id"`
	Text    string  `json:"text"`
	Current int     `json:"current"`
	Total   int     `json:"total"`
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`
	Result  *Course `json:"result,omitempty"`
	cancel  context.CancelFunc
}
type Server struct {
	lib        *Library
	host       string
	ctx        context.Context
	mu         sync.Mutex
	jobs       map[string]*Job
	sharing    *Share
	restricted *Share
	agentLock  chan struct{}
}

func newServer(ctx context.Context, l *Library, host string) *Server {
	return &Server{lib: l, host: host, ctx: ctx, jobs: make(map[string]*Job), agentLock: make(chan struct{}, 1)}
}
func errText(err error) string {
	var disk *os.PathError
	if errors.As(err, &disk) {
		return "本地文件读写失败，请检查空间和权限。"
	}
	if errors.Is(err, context.Canceled) {
		return "操作已取消。"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "处理超时，请稍后再试。"
	}
	return label(err.Error(), 300)
}
func (s *Server) start(work func(context.Context, report) (Course, error)) string {
	ctx, cancel := context.WithCancel(s.ctx)
	j := &Job{ID: newID(), Text: "正在准备", cancel: cancel}
	s.mu.Lock()
	s.jobs[j.ID] = j
	s.mu.Unlock()
	go func() {
		defer cancel()
		var result Course
		var err error
		defer func() {
			if recover() != nil {
				err = errors.New("这份资料无法解析，请检查文件格式。")
			}
			s.mu.Lock()
			j.Done = true
			if err != nil {
				j.Error = errText(err)
			} else {
				j.Result = &result
			}
			s.mu.Unlock()
			time.AfterFunc(15*time.Minute, func() { s.mu.Lock(); delete(s.jobs, j.ID); s.mu.Unlock() })
		}()
		result, err = work(ctx, func(t string, i, n int) { s.mu.Lock(); j.Text = t; j.Current = i; j.Total = n; s.mu.Unlock() })
	}()
	return j.ID
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func getJSON(r *http.Request, v any) error {
	if e := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(v); e != nil {
		return errors.New("无法读取请求内容。")
	}
	return nil
}
func (s *Server) lockedAgent() bool {
	select {
	case s.agentLock <- struct{}{}:
		return true
	default:
		return false
	}
}
func (s *Server) unlockAgent() { <-s.agentLock }

var errBusy = errors.New("另一个 Agent 请求正在处理，请稍候。")

type listing struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Goal      string  `json:"goal"`
	Level     string  `json:"level"`
	Rate      float64 `json:"rate"`
	Daily     int     `json:"daily"`
	Count     int     `json:"count"`
	Days      int     `json:"days"`
	Minutes   int     `json:"minutes"`
	Started   bool    `json:"started"`
	Done      int     `json:"done"`
	Created   int64   `json:"created"`
	Cover     string  `json:"cover"`
	Demo      bool    `json:"demo"`
	Materials int     `json:"materials"`
}

func (l *Library) brief(c Course) listing {
	v := listing{ID: c.ID, Title: c.Title, Goal: c.Goal, Level: c.Level, Rate: c.Rate, Daily: c.Daily, Count: len(c.Lessons), Days: len(c.Schedule), Created: c.Created, Cover: c.Cover, Demo: c.Demo, Materials: len(c.Materials)}
	saved := l.state(c.ID)
	v.Started = saved["last"] != ""
	total := 0.0
	for _, entry := range c.Lessons {
		if passes(saved["progress-"+entry.ID]) > 0 {
			v.Done++
		}
		total += entry.Duration / c.Rate
	}
	v.Minutes = int(total/60 + .99999)
	return v
}
func (s *Server) index() map[string]any {
	l := s.lib
	if s.restricted != nil {
		return map[string]any{"paired": s.restricted.course, "theme": s.restricted.theme}
	}
	rows := []listing{}
	drafts := []listing{}
	for _, c := range l.list(false) {
		rows = append(rows, l.brief(c))
	}
	for _, c := range l.list(true) {
		drafts = append(drafts, l.brief(c))
	}
	theme := "pink"
	_ = read(filepath.Join(l.root, "theme.json"), &theme)
	s.mu.Lock()
	var sharing string
	if s.sharing != nil {
		sharing = s.sharing.course
	}
	s.mu.Unlock()
	return map[string]any{"sharing": sharing, "courses": rows, "drafts": drafts, "agent": l.active(), "codex": codexPath() != "", "custom": l.custom().Name, "speech": l.speech() != nil, "ffmpeg": executable("ffmpeg") != "" && executable("ffprobe") != "", "theme": theme}
}
func (s *Server) upload(r *http.Request) (string, error) {
	mr, e := r.MultipartReader()
	if e != nil {
		return "", errors.New("请重新选择文件。")
	}
	in, e := newIntake(s.lib)
	if e != nil {
		return "", e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(in.dir)
		}
	}()
	var name string
	speech := false
	meta := Course{Review: 8}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("导入中断，压缩包或上传体积异常。")
		}
		switch part.FormName() {
		case "title", "name", "speech":
			data, err := io.ReadAll(io.LimitReader(part, 4096))
			if err != nil {
				return "", err
			}
			switch part.FormName() {
			case "name":
				name = string(data)
			case "speech":
				speech = string(data) == "yes"
			case "title":
				meta.Title = string(data)
			}
		case "file":
			if name == "" {
				name = part.FileName()
			}
			e = in.add(r.Context(), name, part, true)
			name = ""
			if e != nil {
				return "", e
			}
		default:
			return "", errors.New("未识别的文件字段。")
		}
		part.Close()
	}
	keep = true
	return s.start(func(ctx context.Context, notify report) (Course, error) {
		success := false
		defer func() {
			if !success {
				os.RemoveAll(in.dir)
			}
		}()
		var sp *Speech
		if speech {
			sp = s.lib.speech()
			if sp == nil {
				return Course{}, errors.New("未配置本机转写。")
			}
		}
		c, e := in.build(ctx, meta, sp, notify)
		if e != nil {
			return c, e
		}
		if ctx.Err() != nil {
			return c, ctx.Err()
		}
		if e = s.lib.store(&c, true); e != nil {
			return c, e
		}
		success = true
		return c, nil
	}), nil
}

type request struct {
	ID        string     `json:"id"`
	Draft     bool       `json:"draft"`
	Theme     string     `json:"theme"`
	Full      bool       `json:"full"`
	Materials bool       `json:"materials"`
	Course    Course     `json:"course"`
	Changes   []Update   `json:"changes"`
	Agent     Agent      `json:"agent"`
	Note      Note       `json:"note"`
	Question  string     `json:"question"`
	History   []Exchange `json:"history"`
}

func validTheme(v string) bool { return slices.Contains([]string{"pink", "blue", "red", "mono"}, v) }
func (s *Server) api(r *http.Request, op string, p request) (any, error) {
	l := s.lib
	mobile := s.restricted != nil
	if mobile && op != "index" && (p.ID != s.restricted.course || p.Draft || p.Note.Kind == "chat" || !slices.Contains([]string{"course", "state", "read", "write"}, op)) {
		return nil, errors.New("手机仅能使用已连接的这门课。")
	}
	switch op {
	case "index":
		return s.index(), nil
	case "theme":
		if !validTheme(p.Theme) {
			return nil, errors.New("未识别的主题。")
		}
		return true, save(filepath.Join(l.root, "theme.json"), p.Theme)
	case "demo":
		b := Course{Title: "摄影入门", Goal: "用构图与光影讲清画面中的主次", Level: "零基础", Daily: 30, Review: 3, Rate: 1.5, Demo: true}
		return s.start(func(ctx context.Context, notify report) (Course, error) {
			return l.prepare(ctx, b, false, demoFiles(ctx), notify)
		}), nil
	case "job", "cancel":
		s.mu.Lock()
		defer s.mu.Unlock()
		j := s.jobs[p.ID]
		if j == nil {
			return nil, errors.New("任务已结束，请返回课程库查看。")
		}
		if op == "cancel" {
			j.cancel()
		}
		return *j, nil
	case "course":
		c, e := l.load(p.ID, p.Draft)
		if e != nil {
			return nil, e
		}
		v := l.state(p.ID)
		if mobile {
			c.Warnings = nil
			c.Materials = nil
			for i := range c.Lessons {
				entry := &c.Lessons[i]
				entry.Source = ""
				entry.Hash = ""
				entry.Note = ""
			}
			for k := range v {
				if strings.HasPrefix(k, "question-") {
					delete(v, k)
				}
			}
		}
		return map[string]any{"course": c, "state": v}, nil
	case "preview", "plan":
		current, e := l.load(p.Course.ID, p.Draft)
		if e != nil {
			return nil, e
		}
		if current.Rev != p.Course.Rev {
			return nil, errChanged
		}
		c, e := edit(current, p.Course)
		if e != nil {
			return nil, e
		}
		if op == "preview" {
			if !sameSchedule(current, c) {
				c.Schedule = schedule(c.Lessons, c.Daily, c.Review, c.Rate)
			}
			return c, nil
		}
		if !s.lockedAgent() {
			return nil, errBusy
		}
		return s.start(func(ctx context.Context, notify report) (Course, error) {
			defer s.unlockAgent()
			return l.propose(ctx, c, p.Draft, p.Materials, p.Full, notify)
		}), nil
	case "keep":
		return l.keepDraft(p.Course)
	case "commit":
		return l.commit(p.Course, p.Draft)
	case "discard":
		return true, l.discard(p.ID)
	case "state":
		return true, l.update(p.ID, p.Changes, mobile)
	case "read", "write":
		return l.note(p.ID, p.Note, op == "write")
	case "folder":
		dir := filepath.Join(l.root, "courses")
		if p.ID != "" {
			if _, e := l.load(p.ID, false); e != nil {
				return nil, e
			}
			dir = filepath.Join(l.folder(p.ID, false), "notes")
		}
		return true, openPath(dir)
	case "connect", "disconnect", "ask":
		if !s.lockedAgent() {
			return nil, errBusy
		}
		defer s.unlockAgent()
		if op == "connect" {
			return l.connect(r.Context(), p.Agent)
		}
		if op == "disconnect" {
			return true, l.disableAgent()
		}
		answer, err := l.ask(r.Context(), p.Question, p.History, "")
		if err != nil && r.Context().Err() == nil && l.active().Chat && (strings.Contains(err.Error(), "Agent 没有完成") || strings.Contains(err.Error(), "连接不到本机模型")) {
			_ = l.disableAgent()
		}
		return answer, err
	case "share":
		return s.share(p.ID, p.Theme)
	case "unshare":
		s.stopShare()
		return true, nil
	}
	return nil, errors.New("未知请求。")
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; media-src 'self' blob:; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != s.host || r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.host {
		http.Error(w, "拒绝跨站访问", 403)
		return
	}
	mobile := s.restricted != nil
	if r.URL.Path == "/" && r.Method == "GET" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page(nil, "", mobile))
		return
	}
	if r.URL.Path == "/favicon.ico" {
		w.WriteHeader(204)
		return
	}
	if r.Method == "POST" && r.Header.Get("X-StudyLoom") != "1" {
		http.Error(w, "拒绝请求", 403)
		return
	}
	if mobile {
		if r.URL.Path == "/api/pair" && r.Method == "POST" {
			s.restricted.pair(w, r)
			return
		}
		if !s.restricted.trusted(r) {
			reply(w, 401, map[string]string{"error": "请在电脑上查看连接码。"})
			return
		}
	}
	if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/") {
		op := strings.TrimPrefix(r.URL.Path, "/api/")
		var result any
		var err error
		if op == "upload" && !mobile {
			r.Body = http.MaxBytesReader(w, r.Body, maxSize+(40<<20))
			result, err = s.upload(r)
		} else {
			var p request
			if err = getJSON(r, &p); err == nil {
				result, err = s.api(r, op, p)
			}
		}
		if err != nil {
			code := 400
			if errors.Is(err, errChanged) {
				code = 409
			}
			reply(w, code, map[string]string{"error": errText(err)})
			return
		}
		reply(w, 200, result)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method", 405)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	if len(parts) < 2 || mobile && parts[1] != s.restricted.course {
		http.NotFound(w, r)
		return
	}
	c, err := s.lib.load(parts[1], false)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if parts[0] == "asset" && len(parts) == 3 && allowedPath(c, parts[2]) {
		rel := parts[2]
		if mobile && !strings.HasPrefix(rel, "media/") {
			http.NotFound(w, r)
			return
		}
		file, err := courseFile(s.lib.folder(c.ID, false), rel)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		if strings.HasPrefix(rel, "media/") {
			w.Header().Set("Content-Type", "video/mp4")
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			for _, m := range c.Materials {
				if m.File == rel {
					attachment(w, filepath.Base(m.Name))
					break
				}
			}
		}
		http.ServeContent(w, r, rel, time.Time{}, file)
		return
	}
	if !mobile && parts[0] == "notes" {
		attachment(w, safeName(c.Title)+"-课程笔记.md")
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write(s.lib.notesMarkdown(c))
		return
	}
	if !mobile && parts[0] == "export" {
		theme := r.URL.Query().Get("theme")
		if !validTheme(theme) {
			theme = "pink"
		}
		attachment(w, safeName(c.Title)+"-学习网页.zip")
		w.Header().Set("Content-Type", "application/zip")
		if err := s.lib.export(c, w, theme, r.URL.Query().Get("materials") == "1"); err != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	http.NotFound(w, r)
}
func attachment(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}
func openPath(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/open", path)
	case "windows":
		if strings.HasPrefix(path, "http://") {
			cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
		} else {
			cmd = exec.Command("explorer.exe", path)
		}
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return errors.New("无法打开，请检查本机文件管理器。")
	}
	go cmd.Wait()
	return nil
}
func serve(l *Library, pipe, browser bool, port int) error {
	address := fmt.Sprintf("127.0.0.1:%d", port)
	listener, err := net.Listen("tcp", address)
	if err != nil && port != 0 {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := newServer(ctx, l, listener.Addr().String())
	defer server.stopShare()
	httpd := &http.Server{Handler: server, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	link := "http://" + server.host + "/"
	if pipe {
		fmt.Println(link)
		go func() { io.Copy(io.Discard, os.Stdin); cancel(); httpd.Close() }()
	} else {
		fmt.Println("学习工坊已启动", link, "\n关闭此窗口即可停止服务。")
		if browser {
			if err := openPath(link); err != nil {
				fmt.Println("请在本机浏览器中打开上面的地址。")
			}
		}
	}
	if err = httpd.Serve(listener); err != http.ErrServerClosed {
		return err
	}
	return nil
}
