package repository

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

type triggerEventNotice struct {
	Issue    *service.TriggerGithubIssue `json:"github_issue,omitempty"`
	Name     string                      `json:"name,omitempty"`
	Action   string                      `json:"action,omitempty"`
	Business string                      `json:"business_key,omitempty"`
	Entity   string                      `json:"entity_id,omitempty"`
}

func snapshotTriggerEventNotice(b service.Trigger, q service.TriggerAcceptance) triggerEventNotice {
	if b.Kind == "schedule" {
		return triggerEventNotice{Name: noticeField(b.Name, 100)}
	}
	issue := q.Command.GithubIssue
	if issue == nil && q.Native != nil {
		issue = q.Native.GithubIssue()
	}
	if issue != nil {
		saved := *issue
		saved.Title = noticeField(saved.Title, 160)
		return triggerEventNotice{Issue: &saved}
	}
	v := triggerEventNotice{Action: q.Command.Action, Entity: q.Command.EntityID}
	if q.Command.BusinessKey != nil {
		v.Business = *q.Command.BusinessKey
	}
	if q.Native != nil {
		v.Name = q.Native.Name
		// Read only these top-level metadata fields from a native JSON hook.
		var fields struct {
			Name     json.RawMessage `json:"eventName"`
			Event    json.RawMessage `json:"event"`
			Action   json.RawMessage `json:"action"`
			Business json.RawMessage `json:"businessKey"`
			Entity   json.RawMessage `json:"entityId"`
		}
		if json.Unmarshal(q.Native.Body, &fields) == nil {
			v.Name = cmp.Or(v.Name, noticeJSONField(fields.Name), noticeJSONField(fields.Event))
			v.Action = cmp.Or(noticeJSONField(fields.Action), v.Action)
			v.Business = noticeJSONField(fields.Business)
			v.Entity = noticeJSONField(fields.Entity)
		}
	}
	return triggerEventNotice{
		Name: noticeField(v.Name, 96), Action: noticeField(v.Action, 40),
		Business: noticeField(v.Business, 80), Entity: noticeField(v.Entity, 80),
	}
}

func noticeJSONField(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	if _, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return string(raw)
	}
	return ""
}

var noticeFieldPrivate = regexp.MustCompile(`(?i)(?:[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}|(?:https?|ftp)://\S+|www\.\S+|(?:gh[pousr]_|github_pat_|sk[-_]|AKIA)[A-Z0-9_-]{12,})`)
var noticeFieldMarkup = strings.NewReplacer(
	"@", "＠", "<", "＜", ">", "＞", "[", "［", "]", "］", "(", "（", ")", "）",
	"*", "＊", "~", "～", "`", "｀", "\\", "＼", "&", "＆", "|", "｜", ":", "：",
)

func noticeField(raw string, limit int) string {
	clean := strings.Join(strings.Fields(noticeFieldPrivate.ReplaceAllString(redactNoticeText(raw), "[已隐藏]")), " ")
	if runes := []rune(clean); len(runes) > limit {
		clean = string(runes[:limit]) + "…"
	}
	runes := []rune(clean)
	for i, r := range runes {
		if r == '_' && (i == 0 || i == len(runes)-1 || !noticeIdentifierRune(runes[i-1]) || !noticeIdentifierRune(runes[i+1])) {
			runes[i] = '＿'
		}
	}
	return noticeFieldMarkup.Replace(string(runes))
}

func noticeIdentifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

type resultNoticeOrigin struct {
	label string
	link  string
}

type scheduledResultNotice struct {
	Name         string `json:"name"`
	ScheduledFor string `json:"scheduled_for,omitempty"`
}

func (v scheduledResultNotice) origin() resultNoticeOrigin {
	if v.Name == "" {
		return resultNoticeOrigin{}
	}
	label := "定时任务 · " + v.Name
	if v.ScheduledFor != "" {
		label += " · " + v.ScheduledFor
	}
	return resultNoticeOrigin{label: label}
}

// The report input is already authenticated and linked to the original Task.
// Reuse its occurrence snapshot when rendering either an IM card or text.
func scheduledReportOrigin(reportInput string) resultNoticeOrigin {
	start := strings.IndexByte(reportInput, '{')
	if start < 0 {
		return resultNoticeOrigin{}
	}
	var report struct {
		Schedule scheduledResultNotice `json:"scheduled_task"`
	}
	if json.Unmarshal([]byte(reportInput[start:]), &report) != nil {
		return resultNoticeOrigin{}
	}
	return report.Schedule.origin()
}

func (o resultNoticeOrigin) heading() string {
	if o.label == "" {
		return ""
	}
	heading := "[系统消息] " + o.label
	if o.link != "" {
		heading += "\n详情 " + o.link
	}
	return heading
}

func prependResultNotice(origin resultNoticeOrigin, body string) string {
	if heading := origin.heading(); heading != "" && !strings.HasPrefix(body, heading+"\n") {
		return heading + "\n" + strings.TrimPrefix(body, "[系统消息]")
	}
	return body
}

const noticeScheduleTime = "2006-01-02 15:04:05 UTC"

func scheduleResultNotice(name, id string, due time.Time) resultNoticeOrigin {
	return scheduledNotice(name, id, due).origin()
}

func scheduledNotice(name, id string, due time.Time) scheduledResultNotice {
	v := scheduledResultNotice{Name: cmp.Or(noticeField(name, 100), noticeField(id, 100))}
	if !due.IsZero() {
		v.ScheduledFor = due.UTC().Format(noticeScheduleTime)
	}
	return v
}

func loadTriggerEventNotice(ctx context.Context, tx *sql.Tx, task, input string) (resultNoticeOrigin, error) {
	var kind, eventID, action, eventName, title, legacyRepo string
	var raw []byte
	var due sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT b.kind,COALESCE(e.event_id,''),COALESCE(e.action,''),
 COALESCE(p.event_name,''),COALESCE(k.card_title,s.title,''),CASE WHEN e.binding_version=b.version AND b.config->>'adapter'='github_issue' THEN COALESCE(b.config->>'repository','') ELSE '' END,
 e.payload,e.occurred_at
 FROM manager_tasks k JOIN manager_triggers b ON b.id=k.trigger_id AND b.workspace_id=k.workspace_id
 JOIN manager_inputs i ON i.id=$2 AND i.workspace_id=k.workspace_id JOIN manager_sessions s ON s.id=i.session_id AND s.task_id=k.id
 LEFT JOIN manager_inputs original ON original.id=s.initial_input_id AND original.session_id=s.id
 LEFT JOIN manager_trigger_events e ON e.id=COALESCE(i.trigger_event_id,original.trigger_event_id)
   AND e.task_id=k.id AND e.trigger_id=b.id AND e.workspace_id=k.workspace_id AND e.status='accepted'
 LEFT JOIN manager_webhook_payloads p ON p.event_id=e.id
 WHERE k.id=$1`, task, input).Scan(&kind, &eventID, &action, &eventName, &title, &legacyRepo, &raw, &due)
	if err == sql.ErrNoRows {
		return resultNoticeOrigin{}, nil
	}
	if err != nil {
		return resultNoticeOrigin{}, err
	}
	return formatTriggerEventNotice(kind, eventID, action, eventName, title, legacyRepo, due.Time, raw), nil
}

func formatTriggerEventNotice(kind, eventID, action, eventName, title, legacyRepo string, due time.Time, raw []byte) resultNoticeOrigin {
	type eventPayload struct {
		service.TriggerCommand
		Notice triggerEventNotice `json:"notification_context"`
	}
	// Older events predate the snapshot. Missing optional fields are normal.
	var saved eventPayload
	if len(raw) > 0 && json.Unmarshal(raw, &saved) != nil {
		saved = eventPayload{}
	}
	v := saved.Notice
	if kind == "schedule" {
		name := cmp.Or(v.Name, strings.TrimSuffix(title, " · "+due.UTC().Format(noticeScheduleTime)))
		return scheduleResultNotice(name, noticeField(eventID, 100), due)
	}
	if v.Issue == nil && legacyRepo != "" {
		v.Issue = legacyGithubIssue(legacyRepo, saved.Description)
	}
	if issue := v.Issue; issue != nil {
		if repo, ok := service.GithubRepositoryName(issue.Repository); ok && repo == issue.Repository && service.ValidGithubID(issue.Number) {
			label := fmt.Sprintf("GitHub Issue #%d · %s", issue.Number, repo)
			if title := noticeField(issue.Title, 160); title != "" {
				label += " · " + title
			}
			return resultNoticeOrigin{label: label, link: fmt.Sprintf("https://github.com/%s/issues/%d", repo, issue.Number)}
		}
	}
	business := ""
	if saved.BusinessKey != nil {
		business = *saved.BusinessKey
	}
	parts := []string{"Webhook"}
	for _, value := range []string{cmp.Or(v.Name, eventName), eventID} {
		if clean := noticeField(value, 96); clean != "" {
			parts = append(parts, clean)
		}
	}
	for _, field := range []struct{ key, value string }{
		{"action", cmp.Or(v.Action, action)}, {"businessKey", cmp.Or(v.Business, business)},
		{"entityId", cmp.Or(v.Entity, saved.EntityID)},
	} {
		if clean := noticeField(field.value, 80); clean != "" {
			parts = append(parts, field.key+" "+clean)
		}
	}
	if len(parts) == 1 {
		if clean := noticeField(title, 100); clean != "" {
			parts = append(parts, clean)
		}
	}
	return resultNoticeOrigin{label: strings.Join(parts, " · ")}
}

func legacyGithubIssue(repo, description string) *service.TriggerGithubIssue {
	lines := strings.SplitN(description, "\n", 4)
	if len(lines) < 3 || lines[0] != "GitHub repository: "+repo {
		return nil
	}
	line, ok := strings.CutPrefix(lines[2], "GitHub Issue #")
	number, title, found := strings.Cut(line, ": ")
	n, err := strconv.ParseInt(number, 10, 64)
	if !ok || !found || err != nil || lines[1] != fmt.Sprintf("Issue: https://github.com/%s/issues/%d", repo, n) {
		return nil
	}
	return &service.TriggerGithubIssue{Repository: repo, Number: n, Title: title}
}
