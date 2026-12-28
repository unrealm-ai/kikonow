package service

import (
	"slices"

	"github.com/unrealm-ai/kikonow/contracts/prompts"
)

// PlatformChatInstruction is the stable shared policy stored with chat Sessions.
var PlatformChatInstruction = prompts.ChatPolicy(false)

type EmployeePrompt struct {
	Name        string
	Role        string
	Instruction string
}

// ApplyHarnessPrompt renders once for the authorized Engine response. It does
// not update persisted Session configuration or task inputs.
func ApplyHarnessPrompt(cfg *HarnessConfig) {
	switch cfg.Mode {
	case "chat":
		instruction := PlatformChatInstruction
		if cfg.ConfirmationOnly {
			instruction = prompts.ChatPolicy(true)
		}
		cfg.Configuration.Instruction = employeeSection(false, cfg.Employee) + "\n\n" + instruction
		if scene := cfg.ChatScene.instruction(); !cfg.ConfirmationOnly && scene != "" {
			cfg.Configuration.Instruction += "\n\n" + scene
		}
		if cfg.KikoAssistant && !cfg.ConfirmationOnly {
			cfg.Configuration.Instruction += "\n\n" + prompts.SuperAgentPolicy()
		}
		if cfg.ChatPromptSections {
			// Negotiate the dedicated system reminder section without
			// forwarding another copy of the stable chat policy.
			empty := ""
			cfg.ChatTurnInstruction = &empty
		}
	case "task":
		employee := cfg.Employee
		employee.Instruction = cfg.Configuration.Instruction
		policy := prompts.TaskPolicy{Card: cfg.CardToken != "", Todo: cfg.TodoStarted}
		for _, p := range cfg.Resources.PackageSummaries {
			policy.Packages = append(policy.Packages, prompts.CapabilityPackage{Name: p.Name, Description: p.Description})
		}
		cfg.Configuration.Instruction = employeeSection(true, employee) + "\n\n" + prompts.Render("session/task-policy", policy)
		if cfg.ProjectRequireWriteConfirmation {
			cfg.Configuration.Instruction += "\n\n" + prompts.ProjectWriteConfirmation()
		}
	}
	if cfg.FeishuCLIGrant != "" {
		appendTurnBlock(cfg, prompts.Text("turn/feishu-cli"))
	}
	if cfg.WecomCLIGrant != "" {
		appendTurnBlock(cfg, prompts.Text("turn/wecom-cli"))
	}
	if cfg.KikoCLIGrant != "" && len(cfg.KikoCLIScopes) > 0 {
		appendTurnBlock(cfg, prompts.KikoCLI(kikoCLIPromptScopes(cfg.KikoCLIScopes)))
	}
}

func appendTurnBlock(cfg *HarnessConfig, block string) {
	if block == "" {
		return
	}
	if cfg.Mode == "chat" && cfg.ChatTurnInstruction != nil {
		if *cfg.ChatTurnInstruction != "" {
			*cfg.ChatTurnInstruction += "\n\n"
		}
		*cfg.ChatTurnInstruction += block
		return
	}
	cfg.Configuration.Instruction += "\n\n" + block
}

func kikoCLIPromptScopes(scopes []string) prompts.KikoCLIScopes {
	has := func(s string) bool { return slices.Contains(scopes, s) }
	return prompts.KikoCLIScopes{
		Schedule:     has("schedule"),
		EmployeeSelf: has("employee_self"),
		EmployeeFull: has("employee_full"),
		GroupHistory: has("group_history"),
		SpaceHistory: has("space_history"),
		Image:        has("image"),
		ImageEdit:    has("image_edit"),
		Video:        has("video"),
		XhsComment:   has("xhs_comment"),
		XhsNote:      has("xhs_note"),
	}
}

func employeeSection(task bool, employee EmployeePrompt) string {
	return prompts.EmployeeIdentity(prompts.Identity{
		Name: employee.Name, Role: employee.Role, Instruction: employee.Instruction, Task: task,
	})
}
