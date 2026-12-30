package service

import "regexp"

// Task detail bearer links must not cross through chat history.
var taskDetailBearerURL = regexp.MustCompile(`(?i)https?://[^\s<>/"']+/tasks/[A-Za-z0-9_-]{43}([^A-Za-z0-9_-]|$)`)

func RedactTaskDetailBearer(text string) string {
	return taskDetailBearerURL.ReplaceAllString(text, "[任务详情链接]${1}")
}
