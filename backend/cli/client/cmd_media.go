package client

import (
	"errors"
	"fmt"
)

func mediaGroup() groupSpec {
	return groupSpec{
		name:   "media",
		scopes: []string{"image", "image_edit", "video"},
		actions: []commandSpec{
			{group: "media", action: "image", scopes: []string{"image"}, setupFlags: flagsMediaImage},
			{group: "media", action: "edit-image", scopes: []string{"image_edit"}, setupFlags: flagsMediaEditImage},
			{group: "media", action: "video", scopes: []string{"video"}, setupFlags: flagsMediaVideo},
		},
	}
}

func flagsMediaImage() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("media image")
	var prompt, key, ratio string
	b.fs.StringVar(&prompt, "prompt", "", "")
	b.fs.StringVar(&key, "request-key", "", "")
	b.fs.StringVar(&ratio, "aspect-ratio", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("prompt") {
			out["prompt"] = prompt
		}
		if b.set("request-key") {
			out["request_key"] = key
		}
		if b.set("aspect-ratio") {
			out["aspect_ratio"] = ratio
		}
		if err := requireString(out, "prompt"); err != nil {
			return err
		}
		return requireString(out, "request_key")
	}
}

func flagsMediaEditImage() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("media edit-image")
	var sourceKind, sourceID, sourceJSON, prompt, key, ratio string
	b.fs.StringVar(&sourceKind, "source-kind", "", "")
	b.fs.StringVar(&sourceID, "source-id", "", "")
	b.fs.StringVar(&sourceJSON, "source", "", "")
	b.fs.StringVar(&prompt, "prompt", "", "")
	b.fs.StringVar(&key, "request-key", "", "")
	b.fs.StringVar(&ratio, "aspect-ratio", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("source") {
			val, err := decodeAny(sourceJSON)
			if err != nil {
				return fmt.Errorf("--source JSON 解析失败: %w", err)
			}
			out["source"] = val
		}
		if b.set("source-kind") || b.set("source-id") {
			src, _ := out["source"].(map[string]any)
			if src == nil {
				src = map[string]any{}
			}
			if b.set("source-kind") {
				src["kind"] = sourceKind
			}
			if b.set("source-id") {
				src["id"] = sourceID
			}
			out["source"] = src
		}
		if b.set("prompt") {
			out["prompt"] = prompt
		}
		if b.set("request-key") {
			out["request_key"] = key
		}
		if b.set("aspect-ratio") {
			out["aspect_ratio"] = ratio
		}
		if _, ok := out["source"]; !ok {
			return errors.New("缺少必填参数 source（使用 --source-kind + --source-id 或 --source）")
		}
		if err := requireString(out, "prompt"); err != nil {
			return err
		}
		return requireString(out, "request_key")
	}
}

func flagsMediaVideo() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("media video")
	var prompt, key, ratio, taskID string
	var seconds int
	b.fs.StringVar(&prompt, "prompt", "", "")
	b.fs.StringVar(&key, "request-key", "", "")
	b.fs.StringVar(&ratio, "aspect-ratio", "", "")
	b.fs.IntVar(&seconds, "seconds", 0, "")
	b.fs.StringVar(&taskID, "task-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("prompt") {
			out["prompt"] = prompt
		}
		if b.set("request-key") {
			out["request_key"] = key
		}
		if b.set("aspect-ratio") {
			out["aspect_ratio"] = ratio
		}
		if b.set("seconds") {
			out["seconds"] = seconds
		}
		if b.set("task-id") {
			out["task_id"] = taskID
		}
		if err := requireString(out, "prompt"); err != nil {
			return err
		}
		return requireString(out, "request_key")
	}
}
