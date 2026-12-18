package client

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

var errHelpRequested = errors.New("help")

// baseFlags parses optional --json / --input-file before applying explicit flags.
type baseFlags struct {
	fs        *flag.FlagSet
	rawJSON   string
	inputFile string
	visited   map[string]bool
}

func newFlagSet(name string) *baseFlags {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	b := &baseFlags{fs: fs, visited: map[string]bool{}}
	fs.StringVar(&b.rawJSON, "json", "", "直接传入完整 JSON 对象参数")
	fs.StringVar(&b.inputFile, "input-file", "", "从 JSON 文件（或 - 表示 stdin）读取完整参数对象")
	return b
}

// customFlags returns all subcommand-specific flag names (excluding global --json / --input-file).
func (b *baseFlags) customFlags() []string {
	var names []string
	b.fs.VisitAll(func(f *flag.Flag) {
		if f.Name == "json" || f.Name == "input-file" {
			return
		}
		names = append(names, f.Name)
	})
	slices.Sort(names)
	return names
}

func (b *baseFlags) parse(args []string, stdin io.Reader) (map[string]any, error) {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			return nil, errHelpRequested
		}
		if a == "--" {
			break
		}
	}
	if err := b.fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errHelpRequested
		}
		return nil, err
	}
	if b.fs.NArg() > 0 {
		return nil, fmt.Errorf("不支持多余的位置参数: %s", strings.Join(b.fs.Args(), " "))
	}
	b.fs.Visit(func(f *flag.Flag) { b.visited[f.Name] = true })
	if b.visited["json"] && b.visited["input-file"] {
		return nil, errors.New("--json 与 --input-file 不能同时使用")
	}
	out := map[string]any{}
	if b.visited["json"] {
		if err := decodeObject([]byte(b.rawJSON), &out); err != nil {
			return nil, fmt.Errorf("--json 解析失败: %w", err)
		}
	}
	if b.visited["input-file"] {
		raw, err := readInputSource(b.inputFile, stdin)
		if err != nil {
			return nil, fmt.Errorf("读取 --input-file 失败: %w", err)
		}
		if err := decodeObject(raw, &out); err != nil {
			return nil, fmt.Errorf("--input-file JSON 解析失败: %w", err)
		}
	}
	return out, nil
}

func (b *baseFlags) set(name string) bool {
	return b.visited[name]
}

func readInputSource(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		if stdin == nil {
			return nil, errors.New("stdin 不可用")
		}
		return readInput(stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() //nolint:errcheck // Read-only input file.
	return readInput(f)
}

func readInput(r io.Reader) ([]byte, error) {
	const maxInput = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(r, maxInput+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxInput {
		return nil, errors.New("JSON 参数文件不能超过 2 MiB")
	}
	return raw, nil
}

func decodeObject(raw []byte, dst *map[string]any) error {
	var obj map[string]any
	if err := decodeJSON(string(raw), &obj); err != nil {
		return err
	}
	if obj == nil {
		return errors.New("参数必须是 JSON 对象")
	}
	*dst = obj
	return nil
}

func decodeAny(raw string) (any, error) {
	var val any
	if err := decodeJSON(raw, &val); err != nil {
		return nil, err
	}
	return val, nil
}

func decodeJSON(raw string, dst any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if strings.Trim(raw[dec.InputOffset():], " \t\r\n") != "" {
		return errors.New("只允许一个 JSON 值，末尾不能有其他内容")
	}
	return nil
}

type repeatedStringFlag []string

func (r *repeatedStringFlag) String() string { return strings.Join(*r, ",") }
func (r *repeatedStringFlag) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func requireString(out map[string]any, key string) error {
	v, ok := out[key]
	if !ok {
		return fmt.Errorf("缺少必填参数 %s", key)
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return fmt.Errorf("必填参数 %s 必须是非空字符串", key)
	}
	return nil
}
