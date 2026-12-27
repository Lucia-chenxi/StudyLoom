package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func limitedRead(f string, n int64) ([]byte, error) {
	input, err := os.Open(f)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	b, e := io.ReadAll(io.LimitReader(input, n+1))
	if int64(len(b)) > n {
		return nil, errors.New("文件过大。")
	}
	return b, e
}
func executable(name string) string {
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
		return p
	}
	for _, base := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
		if p, err := exec.LookPath(filepath.Join(base, name)); err == nil {
			return p
		}
	}
	return ""
}
func cleanEnv() []string {
	env := []string{}
	for _, key := range []string{"PATH", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SYSTEMROOT", "USER", "TMPDIR", "TEMP", "TMP", "LANG", "LC_ALL", "COMSPEC", "PATHEXT", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	return env
}

type capOutput struct {
	bytes.Buffer
	limit int
}

func (w *capOutput) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{w}, r)
}
func (w *capOutput) Write(p []byte) (int, error) {
	if w.Len()+len(p) > w.limit {
		return 0, errors.New("程序输出过大。")
	}
	return w.Buffer.Write(p)
}
func localCommand(ctx context.Context, timeout time.Duration, bin string, args ...string) ([]byte, error) {
	if bin == "" {
		return nil, errors.New("未找到本机工具。")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(cleanEnv(), "HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "PYTHONNOUSERSITE=1", "PYTHONDONTWRITEBYTECODE=1")
	cmd.WaitDelay = 2 * time.Second
	buf := &capOutput{limit: 16 << 20}
	cmd.Stdout = buf
	err := cmd.Run()
	return buf.Bytes(), err
}

// ISO BMFF headers are sufficient for ordinary MP4 even without FFmpeg.
func mp4Duration(file string) (float64, error) {
	f, e := os.Open(file)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	end, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return 0, e
	}
	var header [40]byte
	start := int64(0)
	be := binary.BigEndian
	moov := false
	for n := 0; start+8 <= end && n < 65536; n++ {
		if _, e = f.ReadAt(header[:8], start); e != nil {
			return 0, e
		}
		size, h := int64(be.Uint32(header[0:4])), int64(8)
		if size == 1 {
			if _, e = f.ReadAt(header[8:16], start+8); e != nil {
				return 0, e
			}
			size = int64(be.Uint64(header[8:16]))
			h = 16
		} else if size == 0 {
			size = end - start
		}
		if size < h || size > end-start {
			break
		}
		box := string(header[4:8])
		if box == "moov" && !moov {
			moov = true
			end = start + size
			start += h
			continue
		}
		if box == "mvhd" && moov && size >= h+32 {
			if _, e = f.ReadAt(header[:32], start+h); e != nil {
				return 0, e
			}
			scale := be.Uint32(header[12:16])
			duration := uint64(be.Uint32(header[16:20]))
			if header[0] == 1 {
				scale = be.Uint32(header[20:24])
				duration = be.Uint64(header[24:32])
			}
			if scale > 0 && duration > 0 {
				return float64(duration) / float64(scale), nil
			}
			break
		}
		start += size
	}
	return 0, errors.New("读取 MP4 时长失败。")
}
func prepareVideo(ctx context.Context, dir string, f source, id string) (float64, string, error) {
	var info struct {
		Streams []struct {
			Codec       string `json:"codec_name"`
			Type        string `json:"codec_type"`
			Disposition struct {
				Attached int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	tool := executable("ffprobe")
	duration, _ := mp4Duration(f.disk)
	convert := !(f.ext == ".mp4" || f.ext == ".m4v")
	if tool != "" {
		b, e := localCommand(ctx, 40*time.Second, tool, "-v", "error", "-protocol_whitelist", "file,pipe", "-show_entries", "stream=codec_name,codec_type:stream_disposition=attached_pic:format=duration", "-of", "json", f.disk)
		if e == nil && json.Unmarshal(b, &info) == nil {
			hasVideo := false
			for _, stream := range info.Streams {
				if stream.Type == "video" && stream.Disposition.Attached == 0 {
					hasVideo = true
					if stream.Codec != "h264" {
						convert = true
					}
				}
				if stream.Type == "audio" && stream.Codec != "aac" && stream.Codec != "mp3" {
					convert = true
				}
			}
			if !hasVideo {
				return 0, "", errors.New("未检测到视频轨道。")
			}
			if d, e := strconv.ParseFloat(info.Format.Duration, 64); e == nil && d > 0 {
				duration = d
			}
		} else {
			return 0, "", errors.New("文件无法解码。")
		}
	}
	if duration <= 0 || duration > 86400 {
		return 0, "", errors.New("时长无效，请使用标准 MP4 或安装 FFmpeg。")
	}
	rel := "media/" + id + ".mp4"
	dest := filepath.Join(dir, rel)
	if convert {
		_, err := localCommand(ctx, 6*time.Hour, executable("ffmpeg"), "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe", "-i", f.disk, "-map", "0:V:0", "-map", "0:a:0?", "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", "-n", dest)
		if err != nil {
			os.Remove(dest)
			return 0, "", errors.New("转码失败，请检查 FFmpeg 或改用 H.264 MP4。")
		}
		if d, e := mp4Duration(dest); e == nil {
			duration = d
		}
	} else if e := os.Rename(f.disk, dest); e != nil {
		return 0, "", e
	}
	return duration, rel, nil
}

var timePrefix = regexp.MustCompile(`(?m)^\[[0-9:.]+\]\s*`)
var markup = regexp.MustCompile(`<[^>]*>`)

func subtitle(v string) string {
	var output strings.Builder
	var stamp string
	var text []string
	flush := func() {
		if stamp != "" && len(text) > 0 {
			output.WriteString("[" + stamp + "] " + strings.Join(text, " ") + "\n")
		}
		stamp = ""
		text = nil
	}
	for _, line := range strings.Split(v, "\n") {
		x := strings.TrimSpace(line)
		if x == "" {
			flush()
			continue
		}
		if strings.Contains(x, "-->") {
			flush()
			stamp = strings.TrimSpace(strings.SplitN(x, "-->", 2)[0])
			stamp = strings.SplitN(strings.ReplaceAll(stamp, ",", "."), ".", 2)[0]
		} else if stamp != "" {
			text = append(text, markup.ReplaceAllString(x, ""))
		}
	}
	flush()
	return strings.TrimSpace(output.String())
}
func embeddedText(ctx context.Context, filename string) string {
	data, e := localCommand(ctx, 90*time.Second, executable("ffmpeg"), "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe", "-i", filename, "-map", "0:s:0", "-f", "srt", "-")
	if e != nil {
		return ""
	}
	return subtitle(decode(data))
}

type Speech struct {
	Python   string `json:"python"`
	Model    string `json:"model"`
	Language string `json:"language"`
}

func (s *Library) speech() *Speech {
	var sp Speech
	if read(filepath.Join(s.root, "speech.json"), &sp) != nil || !filepath.IsAbs(sp.Python) || !filepath.IsAbs(sp.Model) {
		return nil
	}
	if _, err := os.Stat(sp.Python); err != nil {
		return nil
	}
	if _, err := os.Stat(sp.Model); err != nil {
		return nil
	}
	return &sp
}
func (s Speech) run(ctx context.Context, file string) (string, error) {
	script, e := bundle.ReadFile("tools/transcribe.py")
	if e != nil {
		return "", e
	}
	b, e := localCommand(ctx, 8*time.Hour, s.Python, "-I", "-c", string(script), s.Model, file, s.Language)
	if e != nil {
		return "", e
	}
	return strings.TrimSpace(decode(b)), nil
}
func materialText(ctx context.Context, file string) string {
	switch ext(file) {
	case ".srt", ".vtt", ".md", ".txt", ".csv":
		b, e := limitedRead(file, 8<<20)
		if e == nil {
			return decode(b)
		}
	case ".pdf":
		b, e := localCommand(ctx, 50*time.Second, executable("pdftotext"), "-enc", "UTF-8", file, "-")
		if e == nil {
			return decode(b)
		}
	case ".pptx", ".docx":
		z, e := zip.OpenReader(file)
		if e != nil {
			return ""
		}
		defer z.Close()
		out := strings.Builder{}
		remaining := uint64(32 << 20)
		for _, part := range z.File {
			if !(strings.HasPrefix(part.Name, "ppt/slides/slide") || part.Name == "word/document.xml") || part.UncompressedSize64 > remaining {
				continue
			}
			remaining -= part.UncompressedSize64
			f, err := part.Open()
			if err != nil {
				continue
			}
			d := xml.NewDecoder(f)
			for {
				tok, err := d.Token()
				if err != nil {
					break
				}
				if v, ok := tok.(xml.CharData); ok {
					out.Write([]byte(v))
					out.WriteByte(' ')
				}
			}
			f.Close()
		}
		return out.String()
	}
	return ""
}
