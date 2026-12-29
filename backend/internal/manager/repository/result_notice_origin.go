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

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type triggerEventNotice struct {
	TriggerName     string                      `json:"trigger_name,omitempty"`
	DisplayTimezone string                      `json:"display_timezone,omitempty"`
	Issue           *service.TriggerGithubIssue `json:"github_issue,omitempty"`
	Name            string                      `json:"name,omitempty"`
	Action          string                      `json:"action,omitempty"`
	Business        string                      `json:"business_key,omitempty"`
	Entity          string                      `json:"entity_id,omitempty"`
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
	label       string
	link        string
	displayTime string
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
	return resultNoticeOrigin{label: label, displayTime: v.ScheduledFor}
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

// Keep the old UTC layout solely for identifying historical task titles.
const noticeScheduleTime = "2006-01-02 15:04:05 UTC"
const noticeDisplayTime = "2006-01-02 15:04:05"

func displayNoticeTime(at time.Time, zone string) string {
	if at.IsZero() {
		return ""
	}
	loc, err := service.ScheduleLocation(zone)
	if err != nil {
		// A malformed legacy setting must not prevent a result notification.
		loc, err = service.ScheduleLocation("")
		if err != nil {
			loc = time.UTC
		}
	}
	if loc == nil {
		loc = time.UTC
	}
	return at.In(loc).Format(noticeDisplayTime)
}

const noticeTimezoneSQL = `COALESCE((SELECT timezone FROM platform_timezone_settings WHERE singleton),'Asia/Shanghai')`

func withNoticeTime(label string, at time.Time, zone string) string {
	if formatted := displayNoticeTime(at, zone); formatted != "" {
		return label + " · " + formatted
	}
	return label
}

func scheduleResultNotice(name, id string, due time.Time, zone string) resultNoticeOrigin {
	return scheduledNotice(name, id, due, zone).origin()
}

func scheduledNotice(name, id string, due time.Time, zone string) scheduledResultNotice {
	v := scheduledResultNotice{Name: cmp.Or(noticeField(name, 100), noticeField(id, 100))}
	if !due.IsZero() {
		v.ScheduledFor = displayNoticeTime(due, zone)
	}
	return v
}

// Use the accepted event, including after handoff to a different employee.
// Only the formatted, allowlisted event fields are included in the report.
func loadTriggerReport(ctx context.Context, tx *sql.Tx, notice string, src *reportSource, result *service.TaskResult) error {
	var eventID, action, eventName, title, legacyRepo, zone string
	var raw []byte
	var due sql.NullTime
	bg := &triggerReportSource{}
	err := tx.QueryRowContext(ctx, `SELECT k.id,i.id,COALESCE(n.source_turn_id::text,''),n.result_status,n.text,
 s.background_process_count,COALESCE(t.has_unknown_tool_results,false),
 (SELECT count(*) FROM manager_inputs pending WHERE pending.session_id=s.id AND pending.status='queued'),
 COALESCE(t.error->>'code',i.rejection_reason,i.cancel_reason,''),
 b.kind,COALESCE(e.payload->'notification_context'->>'trigger_name',
 CASE WHEN b.kind='schedule' THEN e.payload->'notification_context'->>'name' END,
 CASE WHEN b.version=n.trigger_version THEN b.name END,''),
 COALESCE(e.event_id,''),COALESCE(e.action,''),COALESCE(p.event_name,''),COALESCE(k.card_title,s.title,''),
 CASE WHEN e.binding_version=b.version AND b.config->>'adapter'='github_issue' THEN COALESCE(b.config->>'repository','') ELSE '' END,
 e.payload,e.occurred_at,`+noticeTimezoneSQL+`
 FROM manager_trigger_notifications n JOIN manager_tasks k ON k.id=n.task_id
 JOIN manager_triggers b ON b.id=k.trigger_id AND b.workspace_id=k.workspace_id
 JOIN manager_inputs i ON i.id=n.source_input_id AND i.workspace_id=k.workspace_id
 JOIN manager_sessions s ON s.id=i.session_id AND s.task_id=k.id
 LEFT JOIN manager_turns t ON t.id=n.source_turn_id AND t.input_id=i.id AND t.session_id=s.id
 LEFT JOIN manager_trigger_events e ON e.id=COALESCE(i.trigger_event_id,(
   SELECT original.trigger_event_id FROM manager_sessions base JOIN manager_inputs original ON original.id=base.initial_input_id
   WHERE base.task_id=k.id AND base.trigger_id=b.id AND NOT base.card_handoff_execution LIMIT 1))
   AND e.task_id=k.id AND e.trigger_id=b.id AND e.workspace_id=k.workspace_id AND e.status='accepted'
 LEFT JOIN manager_webhook_payloads p ON p.event_id=e.id
 WHERE n.id=$1`, notice).Scan(&src.task, &src.input, &result.TurnID, &src.status, &src.text, &src.background, &src.unknown, &src.queued, &src.reasonCode, &bg.Kind, &bg.Name,
		&eventID, &action, &eventName, &title, &legacyRepo, &raw, &due, &zone)
	if err != nil {
		return err
	}
	if due.Valid {
		bg.OccurredAt = &due.Time
	}
	bg.Name = noticeField(bg.Name, 100)
	origin := formatTriggerEventNotice(bg.Kind, eventID, action, eventName, title, legacyRepo, due.Time, raw, zone)
	bg.Event = strings.TrimPrefix(origin.heading(), "[系统消息] ")
	bg.DisplayTime = origin.displayTime
	src.trigger = bg
	src.text = strings.TrimPrefix(src.text, "[系统消息]")
	return nil
}

func formatTriggerEventNotice(kind, eventID, action, eventName, title, legacyRepo string, due time.Time, raw []byte, fallbackZone string) resultNoticeOrigin {
	type eventPayload struct {
		service.TriggerCommand
		Notice triggerEventNotice `json:"notification_context"`
		Source string             `json:"source"`
	}
	// Older events predate the snapshot. Missing optional fields are normal.
	var saved eventPayload
	if len(raw) > 0 && json.Unmarshal(raw, &saved) != nil {
		saved = eventPayload{}
	}
	v := saved.Notice
	zone := cmp.Or(v.DisplayTimezone, fallbackZone)
	if saved.Source == "agent_followup" {
		return resultNoticeOrigin{label: withNoticeTime("跟进任务 · "+noticeField(title, 100), due, zone), displayTime: displayNoticeTime(due, zone)}
	}
	if kind == "schedule" {
		name := cmp.Or(v.Name, strings.TrimSuffix(title, " · "+due.UTC().Format(noticeScheduleTime)))
		return scheduleResultNotice(name, noticeField(eventID, 100), due, zone)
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
			return resultNoticeOrigin{label: withNoticeTime(label, due, zone), displayTime: displayNoticeTime(due, zone), link: fmt.Sprintf("https://github.com/%s/issues/%d", repo, issue.Number)}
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
	return resultNoticeOrigin{label: withNoticeTime(strings.Join(parts, " · "), due, zone), displayTime: displayNoticeTime(due, zone)}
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
