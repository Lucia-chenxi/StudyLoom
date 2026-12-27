package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestAgentPlanning(t *testing.T) {
	l, d := example(t)
	var mu sync.Mutex
	var prompts []string
	bad := false
	httpd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Messages []struct{ Content string } }
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) != 1 {
			w.WriteHeader(400)
			return
		}
		prompt := request.Messages[0].Content
		mu.Lock()
		defer mu.Unlock()
		prompts = append(prompts, prompt)
		content := "OK"
		switch {
		case strings.Contains(prompt, "整段课程文字"):
			content = "画面比例与三分法"
		case strings.Contains(prompt, "课程设计师"):
			result := PlanReply{}
			for _, id := range []string{"03", "02", "01"} {
				result.Lessons = append(result.Lessons, Lesson{ID: id, Title: "课 " + id, Topic: "构图", File: "media/99.mp4"})
			}
			if bad {
				result.Lessons[2].ID = "02"
			}
			b, _ := json.Marshal(result)
			content = string(b)
		case strings.Contains(prompt, "概念前置关系"):
			content = `{"order":[2,1]}`
		case strings.Contains(prompt, "学习答疑助手"):
			content = "测试回答"
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	defer httpd.Close()
	ctx := context.Background()
	a, err := l.connect(ctx, Agent{Kind: "local", Endpoint: httpd.URL + "/v1", Model: "stub", Chat: true, Plan: true})
	if err != nil {
		t.Fatal(err)
	}
	if a.Checked == 0 || !l.active().Chat {
		t.Fatal("unverified agent")
	}
	evidenceText := "HEAD_MARK" + strings.Repeat("甲", 14900) + "MID_MARK" + strings.Repeat("乙", 15000) + "TAIL_MARK"
	if err := writeFile(filepath.Join(l.folder(d.ID, true), "evidence", "01.txt"), []byte(evidenceText)); err != nil {
		t.Fatal(err)
	}
	fast, err := l.propose(ctx, d, true, false, false, quiet)
	if err != nil || fast.Lessons[0].ID != "03" || fast.Lessons[0].File != "media/03.mp4" {
		t.Fatal("lesson identity lost")
	}
	mu.Lock()
	if len(prompts) != 2 || strings.Count(prompts[1], "甲")+strings.Count(prompts[1], "乙") > 2400 {
		t.Error("fast scope")
	}
	prompts = nil
	mu.Unlock()
	full, err := l.propose(ctx, d, true, false, true, quiet)
	if err != nil || full.Lessons[0].File != "media/03.mp4" {
		t.Fatal("invalid full analysis")
	}
	mu.Lock()
	everything := strings.Join(prompts, "\n")
	if len(prompts) != 4 || strings.Count(everything, "甲") != 14900 || strings.Count(everything, "乙") != 15000 ||
		!strings.Contains(everything, "MID_MARK") || !strings.Contains(everything, "TAIL_MARK") {
		t.Error("full did not process every segment")
	}
	bad = true
	prompts = nil
	mu.Unlock()
	if _, err = l.propose(ctx, d, true, false, false, quiet); err == nil {
		t.Fatal("accepted duplicate lesson")
	}
	original, _ := l.load(d.ID, true)
	if original.Rev != d.Rev || original.Lessons[0].ID != "01" {
		t.Fatal("preview changed stored draft")
	}
	test := Course{Lessons: []Lesson{{ID: "01", Topic: "A"}, {ID: "02", Topic: "A"}, {ID: "03", Topic: "B"}}}
	if err = l.orderTopics(ctx, a, &test, quiet); err != nil || test.Lessons[0].ID != "03" || test.Lessons[1].ID != "01" {
		t.Fatal("topic order")
	}
	history := []Exchange{}
	for i := 0; i < 12; i++ {
		history = append(history, Exchange{Q: fmt.Sprintf("turn-%02d", i)})
	}
	if _, err = l.ask(ctx, "example", history, ""); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	last := prompts[len(prompts)-1]
	if strings.Contains(last, "turn-05") || !strings.Contains(last, "turn-06") || strings.Contains(last, "HEAD_MARK") {
		t.Error("wrong question context")
	}
	mu.Unlock()
	if err = l.disableAgent(); err != nil || l.active().Chat {
		t.Fatal("disconnect")
	}
	if _, err = l.ask(ctx, "example", history, ""); err == nil {
		t.Fatal("unconnected call")
	}
}
func TestLocalModelEndpoint(t *testing.T) {
	for _, v := range []string{"http://0.0.0.0:8080/v1", "https://example.invalid:8080/v1", "http://localhost:65536/v1", "http://localhost:80/other", "http://localhost:8000/v1?test=yes"} {
		if validEndpoint(v) {
			t.Fatal("invalid endpoint")
		}
	}
	for _, v := range []string{"http://[::1]:8003/v1", "http://127.0.0.1:1234/v1", "http://localhost:11434/v1/chat/completions"} {
		if !validEndpoint(v) {
			t.Fatal("local endpoint rejected")
		}
	}
}
func TestDraftEdits(t *testing.T) {
	l, c := example(t)
	c.Goal = "入门学习"
	c.Daily = 45
	c.Lessons[0], c.Lessons[2] = c.Lessons[2], c.Lessons[0]
	saved, e := l.keepDraft(c)
	if e != nil || saved.Rev <= c.Rev {
		t.Fatal("keep draft")
	}
	if _, e = l.keepDraft(c); e == nil {
		t.Fatal("stale edit")
	}
	other, e := l.load(c.ID, true)
	if e != nil || other.Goal != c.Goal || other.Daily != 45 || other.Lessons[0].ID != "03" {
		t.Fatal("lost preferences")
	}
	if _, e := l.commit(other, true); e != nil {
		t.Fatal(e)
	}
}
