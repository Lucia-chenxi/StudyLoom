package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const help = `StudyLoom · 学习工坊
  studyloom                         在浏览器打开本机课程库
  studyloom serve [--no-open] [--port 17846]
  studyloom import [--draft] [--title 名称] [--daily 90] [--rate 1.5] [--review 8]
                   [--goal 目标] [--level 零基础] [--transcribe] [--plan] [--full] 文件夹或ZIP
  studyloom list [--draft]
  studyloom show [--draft] 课程ID
  studyloom evidence [--draft] 课程ID 课节ID
  studyloom notes 课程ID
  studyloom plan [--draft] [--full] [--materials] 课程ID
  studyloom apply [--draft] 课程ID 计划JSON或-
  studyloom export [--materials] [--theme pink] 课程ID 输出.zip
  studyloom agent codex | local 地址 模型名 | custom 显示名 程序绝对路径 [固定参数...] | off
  studyloom speech Python绝对路径 本地模型目录 [auto|zh|en]
  studyloom home
不加 --draft 会直接入库。plan 只预览。apply --draft 确认入库。`

func out(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
func run(l *Library, args []string) error {
	if len(args) == 0 {
		return serve(l, false, true, 17846)
	}
	ctx := context.Background()
	cmd, args := args[0], args[1:]
	usage := errors.New("参数有误。运行 studyloom help 查看用法。")
	switch cmd {
	case "help", "--help", "-h":
		fmt.Println(help)
		return nil
	case "home":
		fmt.Println(l.root)
		return nil
	case "serve":
		fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		pipe := fs.Bool("pipe", false, "")
		silent := fs.Bool("no-open", false, "")
		port := fs.Int("port", 17846, "")
		if fs.Parse(args) != nil {
			return usage
		}
		return serve(l, *pipe, !*silent, *port)
	case "speech":
		if len(args) < 2 || !filepath.IsAbs(args[0]) || !filepath.IsAbs(args[1]) || executable(args[0]) == "" {
			return usage
		}
		if info, e := os.Stat(args[1]); e != nil || !info.IsDir() {
			return errors.New("请指定本地模型目录。")
		}
		lang := "auto"
		if len(args) > 2 {
			lang = args[2]
		}
		return save(filepath.Join(l.root, "speech.json"), Speech{args[0], args[1], lang})
	case "agent":
		if len(args) == 0 {
			return usage
		}
		config := Agent{Kind: args[0], Plan: true, Chat: true}
		switch args[0] {
		case "off":
			return l.disableAgent()
		case "local":
			if len(args) != 3 {
				return usage
			}
			config.Endpoint = args[1]
			config.Model = args[2]
		case "custom":
			if len(args) < 3 || !filepath.IsAbs(args[2]) || executable(args[2]) == "" || label(args[1], 24) == "" {
				return usage
			}
			if err := l.disableAgent(); err != nil {
				return err
			}
			if e := save(filepath.Join(l.root, "adapter.json"), Custom{label(args[1], 24), args[2], args[3:]}); e != nil {
				return e
			}
		case "codex":
		default:
			return usage
		}
		checked, e := l.connect(ctx, config)
		if e != nil {
			return e
		}
		return out(checked)
	}
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	draft := flags.Bool("draft", false, "")
	full := flags.Bool("full", false, "")
	materials := flags.Bool("materials", false, "")
	plan := flags.Bool("plan", false, "")
	transcribe := flags.Bool("transcribe", false, "")
	theme := flags.String("theme", "pink", "")
	var c Course
	flags.IntVar(&c.Daily, "daily", 90, "")
	flags.IntVar(&c.Review, "review", 8, "")
	flags.Float64Var(&c.Rate, "rate", 1.5, "")
	flags.StringVar(&c.Title, "title", "", "")
	flags.StringVar(&c.Goal, "goal", "", "")
	flags.StringVar(&c.Level, "level", "零基础", "")
	if flags.Parse(args) != nil {
		return usage
	}
	if cmd == "list" {
		items := []listing{}
		for _, c := range l.list(*draft) {
			items = append(items, l.brief(c))
		}
		return out(items)
	}
	if flags.NArg() < 1 {
		return usage
	}
	first := flags.Arg(0)
	if cmd == "import" {
		if c.Title == "" {
			c.Title = stem(filepath.Base(filepath.ToSlash(filepath.Clean(first))))
		}
		result, e := l.prepare(ctx, c, *transcribe, func(in *intake) error { return in.fromPath(ctx, first) }, quiet)
		if e != nil {
			return e
		}
		if *plan {
			p, err := l.propose(ctx, result, true, *materials, *full, quiet)
			if err != nil {
				return fmt.Errorf("%w 草稿保留在 %s", err, result.ID)
			}
			result = p
			if *draft {
				if err := l.store(&result, true); err != nil {
					return err
				}
			}
		}
		if !*draft {
			result, e = l.commit(result, true)
			if e != nil {
				return e
			}
		}
		return out(result)
	}
	c, e := l.load(first, *draft)
	if e != nil {
		return e
	}
	switch cmd {
	case "notes":
		if *draft {
			return usage
		}
		_, e := os.Stdout.Write(l.notesMarkdown(c))
		return e
	case "show":
		return out(c)
	case "evidence":
		if c.lesson(flags.Arg(1)) == nil {
			return usage
		}
		fmt.Println(evidence(l.folder(c.ID, *draft), flags.Arg(1)))
		return nil
	case "plan":
		p, e := l.propose(ctx, c, *draft, *materials, *full, quiet)
		if e != nil {
			return e
		}
		return out(p)
	case "apply":
		if flags.NArg() != 2 {
			return usage
		}
		var p Course
		var src io.Reader = os.Stdin
		if flags.Arg(1) != "-" {
			f, e := os.Open(flags.Arg(1))
			if e != nil {
				return e
			}
			defer f.Close()
			src = f
		}
		if json.NewDecoder(io.LimitReader(src, 32<<20)).Decode(&p) != nil || p.ID != first {
			return errors.New("计划无效或课程编号不匹配。")
		}
		result, e := l.commit(p, *draft)
		if e != nil {
			return e
		}
		return out(result)
	case "export":
		if *draft || !validTheme(*theme) || !strings.HasSuffix(strings.ToLower(flags.Arg(1)), ".zip") {
			return usage
		}
		f, e := os.OpenFile(flags.Arg(1), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		e = l.export(c, f, *theme, *materials)
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
		if e != nil {
			os.Remove(flags.Arg(1))
		}
		return e
	}
	return usage
}
func main() {
	l, e := openLibrary(home())
	if e == nil {
		e = run(l, os.Args[1:])
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, errText(e))
		os.Exit(1)
	}
}
