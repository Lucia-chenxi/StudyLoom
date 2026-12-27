package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func example(t *testing.T) (*Library, Course) {
	t.Helper()
	l, e := openLibrary(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	c, e := l.prepare(ctx, Course{Title: "摄影入门", Review: 8, Demo: true}, false, demoFiles(ctx), quiet)
	if e != nil {
		t.Fatal(e)
	}
	return l, c
}
func TestExample(t *testing.T) {
	l, c := example(t)
	if len(c.Lessons) != 3 || c.Lessons[1].Title != "三分法构图" || c.Lessons[2].Duration != 12 || len(c.Materials) != 4 || len(c.Schedule) != 1 {
		t.Fatalf("unexpected result: %+v", c)
	}
	if len(l.list(false)) != 0 || len(l.list(true)) != 1 {
		t.Fatal("draft not isolated")
	}
	order := c.Lessons
	order[0], order[2] = order[2], order[0]
	order[0].File = "outside"
	order[0].Note = "../oops.md"
	saved, e := l.commit(c, true)
	if e != nil {
		t.Fatal(e)
	}
	if saved.Lessons[0].File != "media/03.mp4" || strings.Contains(saved.Lessons[0].Note, "/") {
		t.Fatal("mapping")
	}
	if _, e := l.commit(c, true); e == nil {
		t.Fatal("reused draft")
	}
	if _, e := l.commit(c, false); e == nil {
		t.Fatal("lost stale edit")
	}
	saved.Lessons[0].ID = saved.Lessons[2].ID
	if _, e := l.commit(saved, false); e == nil {
		t.Fatal("duplicate ids")
	}
}
func TestSchedule(t *testing.T) {
	ls := []Lesson{{ID: "01", Duration: 600}, {ID: "02", Duration: 17000}, {ID: "03", Duration: 47}}
	for _, rate := range []float64{1, 1.5, 2} {
		for _, daily := range []int{10, 30, 90, 200} {
			days := schedule(ls, daily, 8, rate)
			pos := map[string]float64{}
			for _, d := range days {
				if len(d.Parts) == 0 || d.Minutes > daily {
					t.Fatal("over budget")
				}
				for _, p := range d.Parts {
					if p.From != pos[p.ID] || p.To <= p.From {
						t.Fatal("overlap")
					}
					pos[p.ID] = p.To
				}
			}
			for _, entry := range ls {
				if pos[entry.ID] != entry.Duration {
					t.Fatal("omission")
				}
			}
		}
	}
}
func TestArchive(t *testing.T) {
	for _, bad := range []string{"../bad.mp4", "/bad.mp4", "a/../../b.mov", `..\outside.mp4`, "C:/temp/file.mov", "x.symlink"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		h := &zip.FileHeader{Name: bad}
		if bad == "x.symlink" {
			h.SetMode(os.ModeSymlink | 0777)
		}
		w, _ := z.CreateHeader(h)
		w.Write([]byte("empty"))
		z.Close()
		root := t.TempDir()
		s, _ := openLibrary(root)
		_, err := s.prepare(context.Background(), Course{}, false, func(in *intake) error {
			return in.archive(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()))
		}, quiet)
		if err == nil {
			t.Fatal("malformed archive")
		}
		files, _ := os.ReadDir(filepath.Join(root, "drafts"))
		if len(files) != 0 {
			t.Fatal("staging residue")
		}
	}
}
func TestSubtitles(t *testing.T) {
	if !strings.Contains(subtitle("WEBVTT\n\n00:01.00 --> 00:05.50\n示例\n\n"), "[00:01] 示例") {
		t.Fatal("vtt")
	}
	if subtitle("--> \n\n") != "" {
		t.Fatal("empty subtitle")
	}
}
