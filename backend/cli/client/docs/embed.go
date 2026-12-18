// Package docs embeds the structured CLI help copy for `kiko`.
// All model-facing command descriptions, parameter rules, nested schemas, and
// usage examples are maintained centrally in this directory's JSON files so
// wording changes never require editing flag-parsing code.
package docs

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed *.json
var embedded embed.FS

// GroupDoc describes a top-level command group and all of its subcommands.
type GroupDoc struct {
	Group    string      `json:"group"`
	Summary  string      `json:"summary"`
	Workflow string      `json:"workflow,omitempty"`
	Actions  []ActionDoc `json:"actions"`
}

// ActionDoc holds the complete model-facing contract for one CLI subcommand.
type ActionDoc struct {
	Action       string            `json:"action"`
	Summary      string            `json:"summary"`
	Description  string            `json:"description"`
	Usage        []string          `json:"usage"`
	Fields       []FieldDoc        `json:"fields,omitempty"`
	Nested       []NestedSchemaDoc `json:"nested,omitempty"`
	ExamplesHint string            `json:"examples_hint,omitempty"`
	Examples     []ExampleDoc      `json:"examples,omitempty"`
	OutputHint   string            `json:"output_hint,omitempty"`
	EmployeeSelf *ProfileOverride  `json:"employee_self,omitempty"`
	TaskMode     *ProfileOverride  `json:"task_mode,omitempty"`
}

// FieldDoc documents a single CLI flag and its corresponding JSON payload key.
type FieldDoc struct {
	Flag        string `json:"flag"`
	JSONKey     string `json:"json_key,omitempty"`
	Type        string `json:"type"`
	Required    bool   `json:"required,omitempty"`
	Constraints string `json:"constraints,omitempty"`
	Description string `json:"description"`
}

// NestedSchemaDoc expands a structured JSON object or array field.
type NestedSchemaDoc struct {
	Title  string           `json:"title"`
	Fields []NestedFieldDoc `json:"fields"`
}

// NestedFieldDoc documents a single property inside a nested object.
type NestedFieldDoc struct {
	Name        string `json:"name"`
	Spec        string `json:"spec"`
	Description string `json:"description"`
}

// ExampleDoc holds one copy-pasteable CLI usage example.
type ExampleDoc struct {
	Label   string `json:"label,omitempty"`
	Command string `json:"command"`
}

// ProfileOverride projects an ActionDoc for a restricted role or runtime mode.
type ProfileOverride struct {
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	Usage       []string `json:"usage,omitempty"`
	OmitFlags   []string `json:"omit_flags,omitempty"`
}

// View selects the runtime projection used when rendering help text.
type View struct {
	EmployeeSelfOnly bool
	TaskMode         bool
}

// Project returns a copy of ActionDoc projected for the caller's view.
func (a ActionDoc) Project(v View) ActionDoc {
	out := a
	if v.EmployeeSelfOnly && a.EmployeeSelf != nil {
		out = applyOverride(out, a.EmployeeSelf)
	}
	if v.TaskMode && a.TaskMode != nil {
		out = applyOverride(out, a.TaskMode)
	}
	return out
}

func applyOverride(doc ActionDoc, ov *ProfileOverride) ActionDoc {
	if ov.Summary != "" {
		doc.Summary = ov.Summary
	}
	if ov.Description != "" {
		doc.Description = ov.Description
	}
	if len(ov.Usage) > 0 {
		doc.Usage = slices.Clone(ov.Usage)
	}
	if len(ov.OmitFlags) > 0 {
		filtered := make([]FieldDoc, 0, len(doc.Fields))
		for _, f := range doc.Fields {
			if slices.Contains(ov.OmitFlags, f.Flag) {
				continue
			}
			filtered = append(filtered, f)
		}
		doc.Fields = filtered
	}
	return doc
}

// Catalog holds every embedded group doc indexed by group name and action name.
type Catalog struct {
	groups  map[string]GroupDoc
	actions map[string]map[string]ActionDoc
}

// MustLoad parses all embedded group JSON files and panics on invalid authored data.
func MustLoad() *Catalog {
	cat, err := Load()
	if err != nil {
		panic(err)
	}
	return cat
}

// Load reads and validates all embedded group JSON files.
func Load() (*Catalog, error) {
	entries, err := embedded.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("read embedded CLI docs: %w", err)
	}
	cat := &Catalog{
		groups:  make(map[string]GroupDoc, len(entries)),
		actions: make(map[string]map[string]ActionDoc, len(entries)),
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := embedded.ReadFile(entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		var g GroupDoc
		if err := json.Unmarshal(raw, &g); err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		if g.Group == "" {
			return nil, fmt.Errorf("%s: missing group name", entry.Name())
		}
		if _, dup := cat.groups[g.Group]; dup {
			return nil, fmt.Errorf("%s: duplicate group %q", entry.Name(), g.Group)
		}
		cat.groups[g.Group] = g
		actionMap := make(map[string]ActionDoc, len(g.Actions))
		for _, act := range g.Actions {
			if act.Action == "" {
				return nil, fmt.Errorf("%s: missing action name in group %q", entry.Name(), g.Group)
			}
			if _, dup := actionMap[act.Action]; dup {
				return nil, fmt.Errorf("%s: duplicate action %q in group %q", entry.Name(), act.Action, g.Group)
			}
			actionMap[act.Action] = act
		}
		cat.actions[g.Group] = actionMap
	}
	return cat, nil
}

// Group returns the documentation for a command group.
func (c *Catalog) Group(name string) (GroupDoc, bool) {
	g, ok := c.groups[name]
	return g, ok
}

// Action returns the documentation for a subcommand.
func (c *Catalog) Action(group, action string) (ActionDoc, bool) {
	acts, ok := c.actions[group]
	if !ok {
		return ActionDoc{}, false
	}
	a, ok := acts[action]
	return a, ok
}

// AllGroups returns all loaded group docs sorted by group name.
func (c *Catalog) AllGroups() []GroupDoc {
	names := make([]string, 0, len(c.groups))
	for name := range c.groups {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]GroupDoc, 0, len(names))
	for _, name := range names {
		out = append(out, c.groups[name])
	}
	return out
}
