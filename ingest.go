package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/unicode/norm"
)

const maxSize int64 = 100 << 30
const maxEntries = 5000

var videos = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".webm": true, ".mkv": true, ".avi": true, ".flv": true, ".wmv": true, ".ts": true}
var documents = map[string]bool{".pdf": true, ".ppt": true, ".pptx": true, ".docx": true, ".doc": true, ".md": true, ".txt": true, ".srt": true, ".vtt": true, ".webp": true, ".epub": true, ".png": true, ".jpg": true, ".jpeg": true, ".xlsx": true, ".csv": true}

type source struct {
	name, ext, disk, hash string
	size                  int64
}
type intake struct {
	dir     string
	files   []source
	total   int64
	ignored int
}
type report func(string, int, int)

func quiet(string, int, int) {}

type jobReader struct {
	ctx context.Context
	r   io.Reader
}

func (r jobReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
func newIntake(s *Library) (*intake, error) {
	dir := s.folder(newID(), true)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	for _, n := range []string{"media", "evidence", "notes", "materials", "chat", "inbox"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0700); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	return &intake{dir: dir}, nil
}
func normalizeName(original string) (string, error) {
	name := norm.NFC.String(strings.ReplaceAll(original, `\`, "/"))
	if !fs.ValidPath(name) || strings.ContainsAny(name, ":\x00") || len(name) > 2048 || name == "." {
		return "", errors.New("压缩包包含不安全的路径，已停止导入。")
	}
	for _, p := range strings.Split(name, "/") {
		if strings.HasPrefix(p, ".") || p == "__MACOSX" {
			return "", nil
		}
	}
	return name, nil
}
func ext(name string) string  { return strings.ToLower(path.Ext(name)) }
func stem(name string) string { return strings.TrimSuffix(name, path.Ext(name)) }
func decode(b []byte) string {
	if !utf8.Valid(b) {
		if gb, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
			b = gb
		}
	}
	return strings.TrimPrefix(strings.ToValidUTF8(string(b), ""), "\uFEFF")
}

// Never expand user filenames onto disk. All staged media receive generated names.
func (in *intake) add(ctx context.Context, original string, r io.Reader, archive bool) error {
	name, err := normalizeName(original)
	if err != nil {
		return err
	}
	if name == "" {
		return nil
	}
	suffix := ext(name)
	if suffix == ".zip" && archive {
		f, err := os.CreateTemp(filepath.Join(in.dir, "inbox"), "zip-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		defer f.Close()
		n, err := io.Copy(f, io.LimitReader(jobReader{ctx, r}, maxSize+1))
		if err != nil {
			return err
		}
		if n > maxSize {
			return errors.New("压缩包超过 100 GB。")
		}
		return in.archive(ctx, f, n)
	}
	if !videos[suffix] && !documents[suffix] {
		in.ignored++
		return nil
	}
	if len(in.files) >= maxEntries {
		return errors.New("单次最多导入 5000 个文件。")
	}
	f, err := os.CreateTemp(filepath.Join(in.dir, "inbox"), "file-*"+suffix)
	if err != nil {
		return err
	}
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(jobReader{ctx, r}, maxSize-in.total+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	in.total += size
	if in.total > maxSize {
		return errors.New("展开后的资料超过 100 GB。")
	}
	in.files = append(in.files, source{name, suffix, f.Name(), hex.EncodeToString(hash.Sum(nil)), size})
	return nil
}
func (in *intake) archive(ctx context.Context, f io.ReaderAt, n int64) error {
	z, err := zip.NewReader(f, n)
	if err != nil {
		return errors.New("无法读取 ZIP，请使用完整、未加密的 ZIP 文件。")
	}
	if len(z.File) > maxEntries*2 {
		return errors.New("压缩包中的文件或目录过多。")
	}
	for _, member := range z.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if member.Mode()&os.ModeSymlink != 0 {
			return errors.New("压缩包包含链接，已停止导入。")
		}
		if member.FileInfo().IsDir() {
			continue
		}
		if !member.Mode().IsRegular() || member.Flags&1 != 0 {
			return errors.New("请移除加密文件或特殊文件。")
		}
		if member.UncompressedSize64 > uint64(maxSize-in.total) || (member.UncompressedSize64 > 64<<20 && member.UncompressedSize64/(1+member.CompressedSize64) > 500) {
			return errors.New("解压体积异常，已停止导入。")
		}
		r, e := member.Open()
		if e != nil {
			return errors.New("ZIP 内文件无法打开。")
		}
		e = in.add(ctx, decode([]byte(member.Name)), r, false)
		r.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
func (in *intake) fromPath(ctx context.Context, p string) error {
	p = filepath.Clean(p)
	info, err := os.Lstat(p)
	if err != nil {
		return errors.New("找不到输入文件或文件夹。")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("请选择实际文件或文件夹。")
	}
	if !info.IsDir() && ext(p) == ".zip" {
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		defer f.Close()
		return in.archive(ctx, f, info.Size())
	}
	return filepath.WalkDir(p, func(file string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			if file != p && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel := filepath.Base(file)
		if info.IsDir() {
			rel, _ = filepath.Rel(p, file)
		}
		f, e := os.Open(file)
		if e != nil {
			return e
		}
		defer f.Close()
		return in.add(ctx, filepath.ToSlash(rel), f, false)
	})
}

var digits = regexp.MustCompile("[0-9]+")

func natural(v string) string {
	return digits.ReplaceAllStringFunc(strings.ToLower(v), func(n string) string {
		n = strings.TrimLeft(n, "0")
		return fmt.Sprintf("%05d%s", len(n), n)
	})
}
func subkey(n string) string {
	key := stem(strings.ToLower(n))
	for _, suffix := range []string{".zh-cn", ".zh", ".cn", ".chs", ".en", ".zh-hans", ".中文"} {
		key = strings.TrimSuffix(key, suffix)
	}
	return key
}

var numericTitle = regexp.MustCompile(`^(?:(?:video|file|img|vid|lesson|第|课时|第课)?[\d_\s\-#.]+[节章课讲]?)+$`)
var prefixRE = regexp.MustCompile(`^(?:第?\d{1,3}[节章课讲]?[ _.-]+|第\d{1,3}[节章课讲])`)

func displayTitle(f source, id, text string) string {
	v := stem(path.Base(f.name))
	if numericTitle.MatchString(strings.ToLower(v)) {
		if text != "" {
			for _, line := range strings.Split(text, "\n") {
				t := strings.TrimSpace(timePrefix.ReplaceAllString(line, ""))
				if t != "" {
					return label(t, 32)
				}
			}
		}
		return "第 " + id + " 课"
	}
	v = prefixRE.ReplaceAllString(v, "")
	if safeName(v) == "" {
		return "第 " + id + " 课"
	}
	return label(strings.ReplaceAll(v, "_", " "), 90)
}
func (in *intake) build(ctx context.Context, c Course, speech *Speech, notify report) (Course, error) {
	c.ID = filepath.Base(in.dir)
	c.Created = time.Now().UnixMilli()
	c.Title = label(c.Title, 80)
	if c.Title == "" {
		c.Title = "我的课程"
	}
	c.Goal = label(c.Goal, 240)
	c.Level = label(c.Level, 30)
	if c.Daily == 0 {
		c.Daily = 90
	}
	if c.Rate == 0 {
		c.Rate = 1.5
	}
	if c.Review >= c.Daily {
		c.Review = 0
	}
	if c.Level == "" {
		c.Level = "零基础"
	}
	list := in.files
	sort.SliceStable(list, func(i, j int) bool { return natural(list[i].name) < natural(list[j].name) })
	sidecars := map[string]string{}
	seen := map[string]string{}
	var movies []source
	for _, f := range list {
		if videos[f.ext] {
			movies = append(movies, f)
			continue
		}
		rel := fmt.Sprintf("materials/%03d%s", len(c.Materials)+1, f.ext)
		dest := filepath.Join(in.dir, rel)
		if e := os.Rename(f.disk, dest); e != nil {
			return c, e
		}
		c.Materials = append(c.Materials, Material{f.name, rel, f.size})
		c.Bytes += f.size
		if f.ext == ".srt" || f.ext == ".vtt" || f.ext == ".txt" {
			k := subkey(f.name)
			if sidecars[k] == "" || f.ext != ".txt" {
				sidecars[k] = dest
			}
		}
	}
	if len(movies) == 0 {
		return c, errors.New("没有找到可播放的视频。请添加 MP4 或包含视频的 ZIP。")
	}
	if in.ignored > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("已跳过 %d 个不支持的文件。", in.ignored))
	}
	for i, f := range movies {
		if ctx.Err() != nil {
			return c, ctx.Err()
		}
		notify("读取视频时长和字幕", i+1, len(movies))
		if prior := seen[f.hash]; prior != "" {
			c.Warnings = append(c.Warnings, fmt.Sprintf("%s 与第 %s 课内容相同，已去重。", f.name, prior))
			continue
		}
		id := fmt.Sprintf("%02d", len(c.Lessons)+1)
		duration, file, err := prepareVideo(ctx, in.dir, f, id)
		if err != nil {
			c.Warnings = append(c.Warnings, f.name+" 未导入。"+err.Error())
			continue
		}
		if info, err := os.Stat(filepath.Join(in.dir, file)); err == nil {
			c.Bytes += info.Size()
		}
		seen[f.hash] = id
		text, evidence := "", "文件名"
		if companion := sidecars[subkey(f.name)]; companion != "" {
			if b, err := limitedRead(companion, 12<<20); err == nil {
				if ext(companion) == ".txt" {
					text = decode(b)
					evidence = "配套文本"
				} else {
					text = subtitle(decode(b))
					evidence = "配套字幕"
				}
			}
		}
		if strings.TrimSpace(text) == "" {
			original := f.disk
			if _, err := os.Stat(original); err != nil {
				original = filepath.Join(in.dir, file)
			}
			text = embeddedText(ctx, original)
			if text != "" {
				evidence = "内嵌字幕"
			}
		}
		if strings.TrimSpace(text) == "" && speech != nil {
			notify("在本机转写音轨", i+1, len(movies))
			text, err = speech.run(ctx, filepath.Join(in.dir, file))
			if err != nil {
				c.Warnings = append(c.Warnings, f.name+" 未能完成转写，已保留原片。")
			} else if text != "" {
				evidence = "本机转写"
			}
		}
		if ctx.Err() != nil {
			return c, ctx.Err()
		}
		text = strings.TrimSpace(text)
		if text != "" {
			if err := writeFile(filepath.Join(in.dir, "evidence", id+".txt"), []byte(text)); err != nil {
				return c, err
			}
		} else {
			evidence = "文件名"
		}
		topic := path.Base(path.Dir(f.name))
		if topic == "." || topic == "/" || topic == "" {
			topic = "课程内容"
		}
		name := displayTitle(f, id, text)
		lesson := Lesson{ID: id, Title: name, Topic: label(topic, 64), Source: f.name, Duration: duration, File: file, Hash: f.hash, Evidence: evidence, Note: "第" + id + "课 " + safeName(name) + ".md"}
		if text != "" {
			body := timePrefix.ReplaceAllString(text, "")
			if strings.HasPrefix(body, name+"\n") {
				body = strings.TrimPrefix(body, name+"\n")
			}
			lesson.Summary = label(body, 100)
		}
		c.Lessons = append(c.Lessons, lesson)
	}
	if len(c.Lessons) == 0 {
		return c, errors.New("没有可用的视频。请检查文件，或安装 FFmpeg 后重试。")
	}
	if c.Demo {
		c.Cover = "lake"
		c.Guides = map[string]Guide{"构图与光影": {Prep: "选一张风景照，看看天空和地面各占多少。", Question: "地平线上移或下移，画面重点会怎么变？", Test: "想突出天空时，把地平线放在哪条三分线上？"}}
		for i := range c.Lessons {
			c.Lessons[i].Topic = "构图与光影"
		}
	}
	if len(c.Lessons) > 8 {
		same := true
		for _, l := range c.Lessons {
			if l.Topic != c.Lessons[0].Topic {
				same = false
			}
		}
		if same {
			for i := range c.Lessons {
				c.Lessons[i].Topic = "第 " + strconv.Itoa(i/6+1) + " 组"
			}
		}
	}
	os.RemoveAll(filepath.Join(in.dir, "inbox"))
	return c, c.validate()
}
func (s *Library) prepare(ctx context.Context, base Course, transcribe bool, add func(*intake) error, notify report) (Course, error) {
	in, e := newIntake(s)
	if e != nil {
		return Course{}, e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(in.dir)
		}
	}()
	notify("整理本地文件", 0, 0)
	if e := add(in); e != nil {
		return Course{}, e
	}
	var speech *Speech
	if transcribe {
		sp := s.speech()
		if sp == nil {
			return Course{}, errors.New("还未配置本地转写。可先使用字幕或文件名。")
		}
		speech = sp
	}
	c, e := in.build(ctx, base, speech, notify)
	if e != nil {
		return c, e
	}
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	if e = s.store(&c, true); e != nil {
		return c, e
	}
	keep = true
	return c, nil
}
func demoFiles(ctx context.Context) func(*intake) error {
	return func(in *intake) error {
		b, e := bundle.ReadFile("examples/摄影入门.zip")
		if e != nil {
			return e
		}
		return in.archive(ctx, bytes.NewReader(b), int64(len(b)))
	}
}
