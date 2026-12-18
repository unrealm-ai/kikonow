package client

func triggerGroup() groupSpec {
	return groupSpec{
		name:   "trigger",
		scopes: []string{"trigger_result"},
		actions: []commandSpec{
			{group: "trigger", action: "result", scopes: []string{"trigger_result"}, chatOnly: true, setupFlags: flagsTriggerResult},
		},
	}
}

func flagsTriggerResult() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("trigger result")
	var id, cursor string
	b.fs.StringVar(&id, "notification-id", "", "")
	b.fs.StringVar(&cursor, "cursor", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("notification-id") {
			out["notification_id"] = id
		}
		if b.set("cursor") {
			out["cursor"] = cursor
		}
		return nil
	}
}
