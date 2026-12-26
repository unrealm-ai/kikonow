package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	xhs "github.com/unrealm-ai/kikonow/backend/internal/platform/xiaohongshu"
)

type xiaohongshuAccountStore interface {
	RuntimeAccounts(context.Context, string, string, []string) ([]platform.XiaohongshuBinding, error)
}

type xiaohongshuPublicAccount struct {
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
}

func (s *Server) effectiveXiaohongshuAccounts(ctx context.Context, cfg manager.HarnessConfig, actor string) ([]platform.XiaohongshuBinding, error) {
	if s.XiaohongshuAccounts == nil || s.Runtime == nil || !xiaohongshuExecution(cfg) {
		return nil, nil
	}
	packs, err := s.Runtime.Effective(ctx, cfg.WorkspaceID, actor, cfg.AgentID, cfg.Configuration.Capabilities)
	if err != nil {
		return nil, err
	}
	ids := xiaohongshuBindingIDs(packs)
	if len(ids) == 0 {
		return nil, nil
	}
	return s.XiaohongshuAccounts.RuntimeAccounts(ctx, cfg.WorkspaceID, cfg.AgentID, ids)
}

func xiaohongshuExecution(cfg manager.HarnessConfig) bool {
	return cfg.EmployeeResourcesAllowed() && !cfg.ReportOnly && !cfg.ConfirmationOnly && cfg.Configuration.Capabilities != nil
}

func xiaohongshuBindingIDs(packs []platform.CapabilityPackage) []string {
	seen := make(map[string]bool)
	var ids []string
	for _, pack := range packs {
		for _, id := range pack.XiaohongshuBindingIDs {
			if !seen[id] && manager.ValidID(id) {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

type xiaohongshuWriter interface {
	Write(context.Context, string, xhs.Write) error
}

type xiaohongshuDispatchStore interface {
	ProposeXiaohongshu(context.Context, manager.HumanRuntimeScope, string, string, string, json.RawMessage) (manager.XiaohongshuProposal, error)
	ClaimXiaohongshu(context.Context, manager.HumanRuntimeScope, string, string, []string) (manager.XiaohongshuDispatch, bool, error)
	FinishXiaohongshu(context.Context, string, bool) error
}

type xiaohongshuMediaRef struct {
	Path string `json:"path"`
	Sum  string `json:"sha256"`
}
type xiaohongshuPayload struct {
	AccountID string                `json:"account_id"`
	Comment   *xhs.Comment          `json:"comment,omitempty"`
	Title     string                `json:"title,omitempty"`
	Content   string                `json:"content,omitempty"`
	Images    []xiaohongshuMediaRef `json:"images,omitempty"`
	Video     *xiaohongshuMediaRef  `json:"video,omitempty"`
}
type xhsProposeCommentInput struct {
	AccountID string `json:"account_id,omitempty"`
	NoteURL   string `json:"note_url"`
	Text      string `json:"text"`
}
type xhsProposeNoteInput struct {
	AccountID string   `json:"account_id,omitempty"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	Paths     []string `json:"image_paths,omitempty"`
	VideoPath string   `json:"video_path,omitempty"`
}
type xhsSubmitProposalInput struct {
	ProposalID string `json:"proposal_id"`
}

type xiaohongshuOperation struct {
	server   *Server
	store    xiaohongshuDispatchStore
	config   manager.HarnessConfig
	scope    manager.HumanRuntimeScope
	accounts []platform.XiaohongshuBinding
}

func (op xiaohongshuOperation) account(id string) (platform.XiaohongshuBinding, error) {
	if id == "" && len(op.accounts) == 1 {
		return op.accounts[0], nil
	}
	for _, a := range op.accounts {
		if a.AccountID == id {
			return a, nil
		}
	}
	return platform.XiaohongshuBinding{}, manager.Fail("xiaohongshu_account_required", 403, "请从本轮账号列表选择已获授权的账号")
}

func (op xiaohongshuOperation) proposeComment(ctx context.Context, in xhsProposeCommentInput) (manager.XiaohongshuProposal, error) {
	acct, err := op.account(in.AccountID)
	if err != nil {
		return manager.XiaohongshuProposal{}, err
	}
	target, err := xhs.ParseNoteLink(in.NoteURL)
	if err != nil {
		return manager.XiaohongshuProposal{}, manager.Fail("xiaohongshu_invalid_note", 400, "请提供包含完整分享信息的小红书笔记链接")
	}
	comment := xhs.Comment{FeedID: target.ID, Token: target.Token, Content: in.Text}
	if !comment.Valid() {
		return manager.XiaohongshuProposal{}, invalidXiaohongshu()
	}
	p := xiaohongshuPayload{AccountID: acct.AccountID, Comment: &comment}
	review := fmt.Sprintf("使用小红书账号 %q（%q）发表评论。\n目标：https://www.xiaohongshu.com/explore/%s\n评论全文：%s",
		acct.AccountName, acct.AccountID, target.ID, in.Text)
	return op.propose(ctx, acct.ID, "post_comment", review, p)
}

func (op xiaohongshuOperation) submitComment(ctx context.Context, in xhsSubmitProposalInput) (manager.XiaohongshuProposal, error) {
	return op.dispatch(ctx, in.ProposalID, "post_comment")
}

func (op xiaohongshuOperation) proposeNote(ctx context.Context, in xhsProposeNoteInput) (manager.XiaohongshuProposal, error) {
	const action = "publish_note"
	acct, err := op.account(in.AccountID)
	if err != nil {
		return manager.XiaohongshuProposal{}, err
	}
	if (len(in.Paths) == 0) == (in.VideoPath == "") || len(in.Paths) > 9 || len([]rune(in.Title)) > 20 || len([]rune(in.Content)) > 1000 ||
		strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Content) == "" {
		return manager.XiaohongshuProposal{}, invalidXiaohongshu()
	}
	p := xiaohongshuPayload{AccountID: acct.AccountID, Title: in.Title, Content: in.Content}
	if in.VideoPath != "" {
		media, err := op.openMedia(in.VideoPath, true)
		if err != nil {
			return manager.XiaohongshuProposal{}, err
		}
		media.Reader.Close() //nolint:errcheck // Read-only descriptor.
		sum := media.SHA256
		p.Video = &xiaohongshuMediaRef{Path: in.VideoPath, Sum: sum}
		review := fmt.Sprintf("使用小红书账号 %q（%q）公开发布视频。\n标题：%s\n正文全文：%s\n视频：%q (%s)", acct.AccountName, acct.AccountID, in.Title, in.Content, in.VideoPath, sum)
		return op.propose(ctx, acct.ID, action, review, p)
	}
	lines := []string{fmt.Sprintf("使用小红书账号 %q（%q）公开发布图文。", acct.AccountName, acct.AccountID), "标题：" + in.Title, "正文全文：" + in.Content, "图片（按发布顺序；括号内为内容指纹）："}
	seen := map[string]bool{}
	for _, path := range in.Paths {
		if seen[path] {
			return manager.XiaohongshuProposal{}, invalidXiaohongshu()
		}
		seen[path] = true
		media, err := op.openMedia(path, false)
		if err != nil {
			return manager.XiaohongshuProposal{}, err
		}
		media.Reader.Close() //nolint:errcheck // Read-only descriptor.
		sum := media.SHA256
		p.Images = append(p.Images, xiaohongshuMediaRef{Path: path, Sum: sum})
		lines = append(lines, fmt.Sprintf("%q (%s)", path, sum))
	}
	return op.propose(ctx, acct.ID, action, strings.Join(lines, "\n"), p)
}

func (op xiaohongshuOperation) submitNote(ctx context.Context, in xhsSubmitProposalInput) (manager.XiaohongshuProposal, error) {
	return op.dispatch(ctx, in.ProposalID, "publish_note")
}

// Size and signature are checked from the authorized project descriptor. Hash
// the complete file in bounded memory and rewind for the broker transfer.
func (op xiaohongshuOperation) openMedia(name string, video bool) (xhs.Media, error) {
	if op.config.ConversationID == "" || op.server.Service == nil {
		return xhs.Media{}, invalidXiaohongshu()
	}
	conversation := manager.Conversation{ID: op.config.ConversationID, WorkspaceID: op.config.WorkspaceID}
	file, info, err := op.server.Service.OpenProjectFile(conversation, name)
	if err != nil {
		return xhs.Media{}, err
	}
	success := false
	defer func() {
		if !success {
			file.Close() //nolint:errcheck // Read-only descriptor; cleanup cannot change dispatch or validation outcome.
		}
	}()
	max := int64(xhs.MaxImageBytes)
	mediaErr := manager.Fail("xiaohongshu_invalid_image", 400, "请使用项目内单张不超过 32 MB 的 PNG、JPEG 或 WebP 图片")
	if video {
		max = xhs.MaxVideoBytes
		mediaErr = manager.Fail("xiaohongshu_invalid_video", 400, "请使用项目内一个不超过 500 MB 的 MP4 视频")
	}
	if info.Size() < 1 || info.Size() > max {
		return xhs.Media{}, mediaErr
	}
	prefix := make([]byte, min(512, int(info.Size())))
	if _, err := io.ReadFull(file, prefix); err != nil {
		return xhs.Media{}, mediaErr
	}
	ext := xhs.ImageExtension(prefix)
	if video && xhs.ValidVideo(prefix) {
		ext = ".mp4"
	}
	if ext == "" || video != (ext == ".mp4") {
		return xhs.Media{}, mediaErr
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return xhs.Media{}, err
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, info.Size()+1))
	if err != nil || n != info.Size() {
		return xhs.Media{}, mediaErr
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return xhs.Media{}, err
	}
	success = true
	return xhs.Media{MediaSpec: xhs.MediaSpec{Size: n, SHA256: hex.EncodeToString(hash.Sum(nil)), Extension: ext}, Reader: file}, nil
}

func (op xiaohongshuOperation) propose(ctx context.Context, binding, action, review string, p xiaohongshuPayload) (manager.XiaohongshuProposal, error) {
	review = strings.TrimSpace(review)
	if len([]rune(review)) > 2000 || strings.ContainsRune(review, 0) {
		return manager.XiaohongshuProposal{}, manager.Fail("xiaohongshu_review_invalid", 400, "小红书操作预览内容过长或包含无效字符")
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		return manager.XiaohongshuProposal{}, err
	}
	out, err := op.store.ProposeXiaohongshu(ctx, op.scope, binding, action, review, encoded)
	if err == nil {
		op.prepareLocalXiaohongshu(ctx) // Warm up while the proposed action waits for review.
	}
	return out, err
}

func (op xiaohongshuOperation) prepareLocalXiaohongshu(ctx context.Context) bool {
	wake := op.server.XiaohongshuWake
	if wake == nil || wake.Ready(ctx) {
		return true
	}
	if len(op.accounts) != 0 {
		_ = wake.Request() //nolint:errcheck // Best-effort warmup; dispatch rechecks readiness.
	}
	return false
}

func (op xiaohongshuOperation) dispatch(ctx context.Context, id, action string) (manager.XiaohongshuProposal, error) {
	if !manager.ValidID(id) {
		return manager.XiaohongshuProposal{}, invalidXiaohongshu()
	}
	allowed := make([]string, 0, len(op.accounts))
	for _, a := range op.accounts {
		allowed = append(allowed, a.ID)
	}
	if !op.prepareLocalXiaohongshu(ctx) {
		// Nothing was claimed or sent: unlike an unknown write, the same
		// approved proposal can be looked up and submitted once ready.
		return manager.XiaohongshuProposal{}, manager.Fail("xiaohongshu_starting", 503, "小红书服务还未就绪，本次未发送；就绪后可用原提案重试")
	}
	record, claimed, err := op.store.ClaimXiaohongshu(ctx, op.scope, id, action, allowed)
	if err != nil {
		return manager.XiaohongshuProposal{}, err
	}
	out := manager.XiaohongshuProposal{ID: id, Status: record.Status}
	if !claimed {
		if out.Status == "sending" {
			out.Status = "unknown"
		}
		return out, nil
	}
	write, err := op.writePayload(record)
	if err == nil {
		err = op.server.XiaohongshuRuntime.Write(ctx, record.BindingID, write)
		if write.Publish != nil {
			for _, m := range write.Publish.Media {
				m.Reader.Close() //nolint:errcheck // Read-only descriptor; cleanup cannot change dispatch or validation outcome.
			}
		}
	}
	// A transport error, process stop or unknown provider response is not
	// safe to retry. The durable sending claim never becomes executable again.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	if finishErr := op.store.FinishXiaohongshu(recordCtx, id, err == nil); err != nil || finishErr != nil {
		out.Status = "unknown"
		return out, nil
	}
	out.Status = "succeeded"
	return out, nil
}

func (op xiaohongshuOperation) writePayload(record manager.XiaohongshuDispatch) (xhs.Write, error) {
	var p xiaohongshuPayload
	if err := json.Unmarshal(record.Payload, &p); err != nil {
		return xhs.Write{}, err
	}
	a, err := op.account(p.AccountID)
	if err != nil || a.ID != record.BindingID {
		return xhs.Write{}, invalidXiaohongshu()
	}
	out := xhs.Write{AccountID: p.AccountID, Comment: p.Comment}
	if record.Action == "post_comment" && p.Comment != nil && p.Comment.Valid() {
		return out, nil
	}
	if record.Action != "publish_note" || p.Comment != nil {
		return xhs.Write{}, invalidXiaohongshu()
	}
	if (len(p.Images) == 0) == (p.Video == nil) || len(p.Images) > 9 {
		return xhs.Write{}, invalidXiaohongshu()
	}
	pub := xhs.Publish{Title: p.Title, Content: p.Content}
	refs := p.Images
	if p.Video != nil {
		refs = []xiaohongshuMediaRef{*p.Video}
	}
	for _, ref := range refs {
		m, err := op.openMedia(ref.Path, p.Video != nil)
		if err != nil || m.SHA256 != ref.Sum {
			if m.Reader != nil {
				m.Reader.Close() //nolint:errcheck // Read-only descriptor; cleanup cannot change dispatch or validation outcome.
			}
			for _, staged := range pub.Media {
				staged.Reader.Close() //nolint:errcheck // Read-only descriptor; cleanup cannot change dispatch or validation outcome.
			}
			return xhs.Write{}, invalidXiaohongshu()
		}
		pub.Media = append(pub.Media, m)
	}
	out.Publish = &pub
	return out, nil
}

func invalidXiaohongshu() error {
	return manager.Fail("xiaohongshu_invalid_action", 400, "小红书操作参数、媒体文件或提案无效")
}

// CallXiaohongshuCLI executes a CLI-routed Xiaohongshu action using the same
// live account authorization, SHA256 media validation, and proposal state machine
// as the Xiaohongshu MCP endpoint.
func (s *Server) CallXiaohongshuCLI(ctx context.Context, cfg manager.HarnessConfig, actor string, id manager.DelegationIdentity, action string, rawArgs []byte) (any, int) {
	if s.XiaohongshuAccounts == nil || s.Runtime == nil || s.Engines == nil {
		return map[string]any{"error": map[string]string{"code": "xiaohongshu_unavailable", "message": "小红书服务暂不可用"}}, http.StatusServiceUnavailable
	}
	if !xiaohongshuExecution(cfg) {
		return map[string]any{"error": map[string]string{"code": "xiaohongshu_forbidden", "message": "当前轮次无小红书操作权限"}}, http.StatusForbidden
	}
	accounts, err := s.effectiveXiaohongshuAccounts(cfg.ExecutionContext(ctx), cfg, actor)
	if err != nil || len(accounts) == 0 {
		return map[string]any{"error": map[string]string{"code": "xiaohongshu_forbidden", "message": "当前员工没有已授权的小红书账号"}}, http.StatusForbidden
	}
	if action == "accounts" {
		out := make([]xiaohongshuPublicAccount, 0, len(accounts))
		for _, a := range accounts {
			out = append(out, xiaohongshuPublicAccount{AccountID: a.AccountID, Name: a.AccountName})
		}
		return map[string]any{"accounts": out}, http.StatusOK
	}
	store, ok := s.Engines.(xiaohongshuDispatchStore)
	if !ok || s.XiaohongshuRuntime == nil {
		return map[string]any{"error": map[string]string{"code": "xiaohongshu_unavailable", "message": "小红书发布服务暂不可用"}}, http.StatusServiceUnavailable
	}
	op := xiaohongshuOperation{server: s, store: store, config: cfg, scope: manager.HumanRuntimeScope{Identity: id, InputID: cfg.InputID}, accounts: accounts}
	decode := func(dst any) error {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		return dec.Decode(dst)
	}
	var out manager.XiaohongshuProposal
	switch action {
	case "propose-comment":
		var in xhsProposeCommentInput
		if err = decode(&in); err == nil {
			out, err = op.proposeComment(ctx, in)
		} else {
			err = invalidXiaohongshu()
		}
	case "submit-comment":
		var in xhsSubmitProposalInput
		if err = decode(&in); err == nil {
			out, err = op.submitComment(ctx, in)
		} else {
			err = invalidXiaohongshu()
		}
	case "propose-note":
		if cfg.ConversationID == "" || s.Service == nil {
			return map[string]any{"error": map[string]string{"code": "xiaohongshu_forbidden", "message": "当前场景不支持发布小红书笔记"}}, http.StatusForbidden
		}
		var in xhsProposeNoteInput
		if err = decode(&in); err == nil {
			out, err = op.proposeNote(ctx, in)
		} else {
			err = invalidXiaohongshu()
		}
	case "submit-note":
		if cfg.ConversationID == "" || s.Service == nil {
			return map[string]any{"error": map[string]string{"code": "xiaohongshu_forbidden", "message": "当前场景不支持发布小红书笔记"}}, http.StatusForbidden
		}
		var in xhsSubmitProposalInput
		if err = decode(&in); err == nil {
			out, err = op.submitNote(ctx, in)
		} else {
			err = invalidXiaohongshu()
		}
	default:
		return map[string]any{"error": map[string]string{"code": "invalid_argument", "message": "不支持的小红书命令"}}, http.StatusBadRequest
	}
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "xiaohongshu_unavailable", http.StatusServiceUnavailable, "小红书操作暂时不可用；无法核对结果时不要重发"
	var failure *manager.Error
	if errors.As(err, &failure) {
		code, status, message = failure.Code, failure.Status, failure.Message
	}
	return map[string]any{"error": map[string]string{"code": code, "message": message}}, status
}
