package client

func xhsGroup() groupSpec {
	return groupSpec{
		name:   "xhs",
		scopes: []string{"xhs_comment", "xhs_note"},
		actions: []commandSpec{
			{group: "xhs", action: "accounts", scopes: []string{"xhs_comment", "xhs_note"}, setupFlags: flagsNoArgs("xhs accounts")},
			{group: "xhs", action: "propose-comment", scopes: []string{"xhs_comment"}, setupFlags: flagsXhsProposeComment},
			{group: "xhs", action: "submit-comment", scopes: []string{"xhs_comment"}, setupFlags: flagsXhsSubmit("xhs submit-comment")},
			{group: "xhs", action: "propose-note", scopes: []string{"xhs_note"}, setupFlags: flagsXhsProposeNote},
			{group: "xhs", action: "submit-note", scopes: []string{"xhs_note"}, setupFlags: flagsXhsSubmit("xhs submit-note")},
		},
	}
}

func flagsXhsProposeComment() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("xhs propose-comment")
	var accountID, noteURL, text string
	b.fs.StringVar(&accountID, "account-id", "", "")
	b.fs.StringVar(&noteURL, "note-url", "", "")
	b.fs.StringVar(&text, "text", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("account-id") {
			out["account_id"] = accountID
		}
		if b.set("note-url") {
			out["note_url"] = noteURL
		}
		if b.set("text") {
			out["text"] = text
		}
		if err := requireString(out, "note_url"); err != nil {
			return err
		}
		return requireString(out, "text")
	}
}

func flagsXhsProposeNote() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("xhs propose-note")
	var accountID, title, content, videoPath string
	var images repeatedStringFlag
	b.fs.StringVar(&accountID, "account-id", "", "")
	b.fs.StringVar(&title, "title", "", "")
	b.fs.StringVar(&content, "content", "", "")
	b.fs.StringVar(&videoPath, "video-path", "", "")
	b.fs.Var(&images, "image-path", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("account-id") {
			out["account_id"] = accountID
		}
		if b.set("title") {
			out["title"] = title
		}
		if b.set("content") {
			out["content"] = content
		}
		if len(images) > 0 {
			out["image_paths"] = []string(images)
		}
		if b.set("video-path") {
			out["video_path"] = videoPath
		}
		if err := requireString(out, "title"); err != nil {
			return err
		}
		return requireString(out, "content")
	}
}

func flagsXhsSubmit(name string) func() (*baseFlags, func(*baseFlags, map[string]any) error) {
	return func() (*baseFlags, func(*baseFlags, map[string]any) error) {
		b := newFlagSet(name)
		var id string
		b.fs.StringVar(&id, "proposal-id", "", "")
		return b, func(b *baseFlags, out map[string]any) error {
			if b.set("proposal-id") {
				out["proposal_id"] = id
			}
			return requireString(out, "proposal_id")
		}
	}
}
