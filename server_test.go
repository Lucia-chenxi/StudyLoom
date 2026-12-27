package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func httpCall(t *testing.T, client *http.Client, address, op string, body any, want int) []byte {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", address+"api/"+op, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-StudyLoom", "1")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.TrimSuffix(address, "/"))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s returned %d, expected %d", op, resp.StatusCode, want)
	}
	result, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func requestRange(t *testing.T, client *http.Client, address string, want int) []byte {
	t.Helper()
	req, _ := http.NewRequest("GET", address, nil)
	req.Header.Set("Range", "bytes=5-27")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		t.Fatalf("range returned %d instead of %d", res.StatusCode, want)
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func TestPhonePairing(t *testing.T) {
	l, d := example(t)
	d.Lessons[0].Source = "private-folder/original-name.mp4"
	if err := l.store(&d, true); err != nil {
		t.Fatal(err)
	}
	c, err := l.commit(d, true)
	if err != nil {
		t.Fatal(err)
	}
	lesson := c.Lessons[0]
	text := "private question"
	if err = l.update(c.ID, []Update{{Key: "question-01", Value: &text}}, false); err != nil {
		t.Fatal(err)
	}
	s := newServer(context.Background(), l, "unused")
	result, err := s.listenShare("127.0.0.1", c.ID, "blue")
	if err != nil {
		t.Fatal(err)
	}
	defer s.stopShare()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 4 * time.Second, Jar: jar}
	url := result["url"]
	file := url + "asset/" + c.ID + "/" + lesson.File
	httpCall(t, client, url, "index", nil, 401)
	requestRange(t, client, file, 401)
	httpCall(t, client, url, "pair", map[string]string{"code": "invalid"}, 403)
	code := map[string]string{"code": result["code"]}
	httpCall(t, client, url, "pair", code, 200)
	httpCall(t, client, url, "pair", code, 403)
	response := httpCall(t, client, url, "index", nil, 200)
	if bytes.Contains(response, []byte("agent")) || !bytes.Contains(response, []byte(c.ID)) {
		t.Fatal("unexpected course index")
	}
	r := request{ID: c.ID}
	detail := httpCall(t, client, url, "course", r, 200)
	for _, item := range []string{text, lesson.Hash, lesson.Source, lesson.Note, "materials/"} {
		if item != "" && bytes.Contains(detail, []byte(item)) {
			t.Fatalf("mobile received private metadata %q", item)
		}
	}
	raw, err := os.ReadFile(filepath.Join(l.folder(c.ID, false), lesson.File))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(requestRange(t, client, file, 206), raw[5:28]) {
		t.Fatal("range mismatch")
	}
	for _, op := range []string{"share", "connect", "folder", "ask", "theme", "plan", "job", "upload", "commit", "discard"} {
		httpCall(t, client, url, op, r, 400)
	}
	requestRange(t, client, url+"asset/"+c.ID+"/"+c.Materials[0].File, 404)
	requestRange(t, client, url+"notes/"+c.ID, 404)
	requestRange(t, client, url+"export/"+c.ID, 404)
	httpCall(t, client, url, "course", request{ID: newID()}, 400)
	httpCall(t, client, url, "course", request{ID: c.ID, Draft: true}, 400)
	r.Note = Note{Lesson: "01", Kind: "chat"}
	httpCall(t, client, url, "read", r, 400)
	r.Note = Note{Lesson: "01", Text: "Mobile note"}
	httpCall(t, client, url, "write", r, 200)
	httpCall(t, client, url, "write", r, 409)
	saved, err := l.note(c.ID, Note{Lesson: "01"}, false)
	if err != nil || saved == nil || *saved != r.Note.Text {
		t.Fatal("note not saved")
	}
	r.Changes = []Update{{Key: "question-01", Value: &text}}
	httpCall(t, client, url, "state", r, 400)
	progress := `{"passes":1,"position":0,"ranges":[]}`
	r.Changes = []Update{{Key: "progress-01", Value: &progress}}
	httpCall(t, client, url, "state", r, 200)
	if l.brief(c).Done != 1 {
		t.Fatal("missing completion")
	}
	s.stopShare()
	if _, e := client.Get(file); e == nil {
		t.Fatal("phone still connected")
	}
}
func TestExportPrivacy(t *testing.T) {
	l, d := example(t)
	d.Lessons[0].Source = "private-folder/original-name.mp4"
	if err := l.store(&d, true); err != nil {
		t.Fatal(err)
	}
	d.Title = "Example </script><script>bad()</script>"
	c, e := l.commit(d, true)
	if e != nil {
		t.Fatal(e)
	}
	n := Note{Lesson: "01", Text: "DO_NOT_EXPORT_NOTE"}
	if _, err := l.note(c.ID, n, true); err != nil {
		t.Fatal(err)
	}
	if _, err := l.note(c.ID, Note{Lesson: "01", Kind: "chat", Text: `{"example":"DO_NOT_EXPORT_CHAT"}`}, true); err != nil {
		t.Fatal(err)
	}
	for _, withFiles := range []bool{true, false} {
		var buf bytes.Buffer
		if err := l.export(c, &buf, "red", withFiles); err != nil {
			t.Fatal(err)
		}
		reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		expected := 1 + len(c.Lessons)
		if withFiles {
			expected += len(c.Materials)
		}
		if len(reader.File) != expected {
			t.Fatal("unexpected file count")
		}
		for _, f := range reader.File {
			if f.Name != "index.html" {
				if !allowedPath(c, f.Name) || !withFiles && strings.HasPrefix(f.Name, "materials/") {
					t.Fatal("unapproved file")
				}
				continue
			}
			r, _ := f.Open()
			page, _ := io.ReadAll(r)
			r.Close()
			for _, marker := range []string{"DO_NOT_EXPORT_", c.Lessons[0].Hash, c.Lessons[0].Source, l.root, "</script><script>bad()", "{{CSS}}", "{{JS}}"} {
				if bytes.Contains(page, []byte(marker)) {
					t.Fatalf("private content or template error %q", marker)
				}
			}
		}
	}
}
func TestLocalAccess(t *testing.T) {
	l, d := example(t)
	d.Lessons[0].Source = "private-folder/original-name.mp4"
	if err := l.store(&d, true); err != nil {
		t.Fatal(err)
	}
	c, e := l.commit(d, true)
	if e != nil {
		t.Fatal(e)
	}
	s := newServer(context.Background(), l, "127.0.0.1:15551")
	for _, scenario := range []struct {
		host, origin, mark string
		status             int
	}{
		{s.host, "", "", 403}, {"unknown", "", "1", 403}, {s.host, "http://unexpected", "1", 403},
		{s.host, "http://" + s.host, "1", 200},
	} {
		req := httptest.NewRequest("POST", "http://"+scenario.host+"/api/index", strings.NewReader("{}"))
		req.Header.Set("Origin", scenario.origin)
		req.Header.Set("X-StudyLoom", scenario.mark)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != scenario.status {
			t.Fatal("origin check")
		}
	}
	for _, file := range []string{"course.json", "notes/01.md", "evidence/01.txt", "media/../../other", "media/19.mp4"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "http://"+s.host+"/asset/"+c.ID+"/"+file, nil))
		if w.Code != 404 {
			t.Fatal("invalid asset path")
		}
	}
}
