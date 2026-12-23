package repository

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestManagerRuntimeInheritedImageHandoff(t *testing.T) {
	t.Setenv("KIKO_TEST_ARK_MODEL", "")
	testManagerRuntime(t, "handoff-images")
}

func TestManagerRuntimeImageEditHandoff(t *testing.T) {
	testManagerRuntime(t, "handoff-image-edit")
}

var handoffImageFile = regexp.MustCompile(`"file_id"\s*:\s*"([0-9a-f-]{36})"`)
var imageRecipient = regexp.MustCompile(`IMAGE-HANDOFF-TO=([0-9a-f-]{36})`)
var imageUpload = regexp.MustCompile(`attachment_id=([0-9a-f-]{36})`)

func imageHandoffReply(t *testing.T, w http.ResponseWriter, req runtimeRequest, user string, results []string) {
	t.Helper()
	call := func(name string, args any) {
		for _, tool := range req.Tools {
			if tool.Function.Name == name || strings.HasSuffix(tool.Function.Name, "__"+name) {
				humanToolStream(t, w, []string{tool.Function.Name}, []any{args})
				return
			}
		}
		t.Errorf("missing tool %s", name)
		humanTextStream(t, w, "工具不可用")
	}
	edit := strings.Contains(user, "编辑上传的商品图")
	target := imageRecipient.FindStringSubmatch(user)
	if len(target) != 2 {
		t.Error("missing image recipient")
		humanTextStream(t, w, "缺少接手员工")
		return
	}
	if len(results) == 0 {
		goal := imageCardGoal
		if edit {
			goal = "把原图中的红色瓶身改成绿色，保留背景和构图。"
		}
		call("task_cards__task_card_create", map[string]string{"goal": goal, "title": imageCardTitle, "request_key": "image-card"})
		return
	}
	id := receiptID(req, cardFieldID)
	if id == "" || strings.Contains(results[len(results)-1], "not found") || strings.Contains(results[len(results)-1], `"error"`) {
		t.Errorf("card or handoff failed: %.450s", results[len(results)-1])
		humanTextStream(t, w, "无法交接")
		return
	}
	args := map[string]any{"task_id": id, "target_employee_id": target[1], "summary": "尚未生成图片。"}
	if edit {
		if len(results) == 1 {
			match := imageUpload.FindStringSubmatch(user)
			if len(match) != 2 {
				t.Error("missing product attachment")
				humanTextStream(t, w, "缺少附件")
				return
			}
			call("task_cards__file_materialize", map[string]any{"file": map[string]string{"kind": "input_attachment", "id": match[1]}})
			return
		}
		var file struct {
			Path string `json:"path"`
		}
		if json.Unmarshal([]byte(results[1]), &file) != nil || file.Path == "" {
			t.Errorf("materialize product: %.350s", results[1])
			humanTextStream(t, w, "无法读取原图")
			return
		}
		args["files"] = []map[string]string{{"kind": "project_file", "path": file.Path}}
		args["summary"] = "IMAGE-EDIT-RECEIVED 原图已随卡交接。"
	}
	if len(results) == 1 || edit && len(results) == 2 {
		call("task_card_handoff", args)
		return
	}
	humanTextStream(t, w, "已交接。")
}
