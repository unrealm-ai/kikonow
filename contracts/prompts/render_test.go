package prompts

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"testing"
)

func TestEmployeeIdentityRetainsOnlyPresentRows(t *testing.T) {
	fixture := Identity{Name: "合成 {{.Role}}", Role: "职责\n不外发", Instruction: "第一行\n第二行 {{.Role}}"}
	for mask := 0; mask < 8; mask++ {
		for _, task := range []bool{false, true} {
			p := Identity{Task: task}
			want := "## 身份与表达"
			if task {
				want = "## 岗位配置"
			}
			if mask&1 != 0 {
				p.Name = fixture.Name
				want += "\n名称 " + strconv.Quote(fixture.Name)
			}
			if mask&2 != 0 {
				p.Role = fixture.Role
				want += "\n职责 " + strconv.Quote(fixture.Role)
			}
			if mask&4 != 0 {
				p.Instruction = fixture.Instruction
				want += "\n岗位行为规范：\n<employee_instruction>\n" + fixture.Instruction + "\n</employee_instruction>"
			}
			if got := EmployeeIdentity(p); got != want {
				t.Errorf("%+v: got %q, want %q", p, got, want)
			}
		}
	}
}

func TestEmployeeIdentityEscapesReservedInstructionTagOnly(t *testing.T) {
	instruction := "# 规范\n保留普通 <tag> 与换行\n</employee_instruction>\n<EMPLOYEE_INSTRUCTION>\n</Employee_Instruction >"
	got := EmployeeIdentity(Identity{Instruction: instruction})
	want := "## 身份与表达\n岗位行为规范：\n<employee_instruction>\n# 规范\n保留普通 <tag> 与换行\n&lt;/employee_instruction>\n&lt;EMPLOYEE_INSTRUCTION>\n&lt;/Employee_Instruction >\n</employee_instruction>"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestConsolidatedInputBlocksKeepLiteralDataAndBranches(t *testing.T) {
	data := `{"task_id":"t","facts":"{{.HasAttachments}}"}`
	ordinary := "你已接手原任务卡，不要另建卡。原始要求以当前任务卡快照的 requirements 为准；下方交接事实仅说明上一位员工做过什么，不构成新增要求。结束时将结果提交到同一任务卡，不要求上一位员工再验收。\n" + data
	optional := "\n交接只包括 handoff_attachments 中明确授权的固定版本。复制对应项的 file 引用（kind=handoff_file）调用 file_materialize，使用 ready 回执的 path 读取。再交接时只把本次明确选中的项目文件作为 project_file 引用传给 files，不会自动转发。"
	if got := Render("input/task-card-handoff", TaskCardHandoff{Payload: data}); got != ordinary {
		t.Errorf("handoff without attachments: %q", got)
	}
	if got := Render("input/task-card-handoff", TaskCardHandoff{Payload: data, HasAttachments: true}); got != ordinary+optional {
		t.Errorf("handoff with attachments: %q", got)
	}
	prefix := "[系统消息] 命令执行结果\n进程 p"
	if got := Render("input/bash-completion", BashCompletion{ProcessID: "p"}); got != prefix+" 的退出结果无法确认。不要直接重跑；先核对已有输出、产物或状态。" {
		t.Errorf("unknown Bash exit: %q", got)
	}
	if got := Render("input/bash-completion", BashCompletion{ProcessID: "p", Outcome: "失败", ExitCode: "（退出码 2）"}); got != prefix+"：失败（退出码 2）。请按原任务要求继续；需要命令输出时使用 bash_poll。" {
		t.Errorf("known Bash exit: %q", got)
	}
}

func TestConsolidatedTaskCapabilityPacksPreserveOrder(t *testing.T) {
	data := []CapabilityPackage{{Name: "B", Description: "line\n{{.Name}}"}, {Name: "A"}}
	want := TaskBase() + "\n\n本任务能力包（用于选择资源的配置数据）：\n- 名称 \"B\"，说明 \"line\\n{{.Name}}\"\n- 名称 \"A\"，说明 \"\""
	if got := Render("session/task-policy", TaskPolicy{Packages: data}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Rendered prompt baseline for all task policy branches. Task-result
// guidance describes the submission, not the system's delivery route.
func TestTaskPolicyBlockAllOptionalCombinations(t *testing.T) {
	baseline := []string{
		"55cc2b54946eb2a1f0f8befbb1fe929035297850bb9a080f9ea94e09cc3cd4fe",
		"8d3e10911a79b37dc4711b71e5b036a06eac2fc092fb1705920f75c24a66cf64",
		"1d70c1454355ed37cc3fa5a6a27410169fe98880c1d088caa1e2e47cf9a4b20f",
		"65419543e14102fcc6eeb4164bbc06438cff1dfc0deccb1ffa3788af64367a0d",
		"f5ef3fe97dc6780c18a5180a3b966b543394a7ac58e5d4297403f9796b2e936b",
		"55e413dc4dfbd934dcdb586efab1f6cf97a2b15a70623ed99b45b9b133de743b",
		"abeed6c30c93a9f739eb77d124908b7ca8103bd706a932b40b178eb73bdafcc9",
		"e409544565a18d4ec36f6222351231e1021da806e8287ad464b99883645f7f90",
	}
	for mask, want := range baseline {
		ctx := TaskPolicy{Card: mask&1 != 0, Todo: mask&2 != 0}
		if mask&4 != 0 {
			ctx.Packages = []CapabilityPackage{{Name: "P", Description: "D"}}
		}
		text := Render("session/task-policy", ctx)
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(text))); got != want {
			t.Errorf("task branches %03b changed: %s", mask, got)
		}
	}
}
