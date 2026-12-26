package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) smsSettingsRoutes(m *http.ServeMux) {
	if s.SMSSettings == nil {
		return
	}
	m.HandleFunc("GET /api/v1/platform/sms-settings", s.wrap("GET /api/v1/platform/sms-settings", s.smsSettingsGet))
	m.HandleFunc("PATCH /api/v1/platform/sms-settings", s.wrap("PATCH /api/v1/platform/sms-settings", s.smsSettingsSave))
	m.HandleFunc("POST /api/v1/platform/sms-settings/test", s.wrap("POST /api/v1/platform/sms-settings/test", s.smsSettingsTest))
}

func (s *Server) smsSettingsGet(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.SMSSettings.Get(r.Context(), actor.ID)
	return out, 200, err
}

func (s *Server) smsSettingsSave(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	in, err := decodeSMSSettings(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.SMSSettings.Save(r.Context(), actor.ID, in)
	return out, 200, err
}

func (s *Server) smsSettingsTest(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	in, err := decodeSMSSettings(r)
	if err != nil {
		return nil, 0, err
	}
	token, err := s.SMSSettings.Test(r.Context(), actor.ID, in)
	return map[string]any{"ok": true, "test_receipt": token}, 200, err
}

func decodeSMSSettings(r *http.Request) (service.SMSSettingsDraft, error) {
	var in struct {
		Version            *int64  `json:"version"`
		Enabled            *bool   `json:"enabled"`
		Provider           *string `json:"provider"`
		SignName           *string `json:"sign_name"`
		TemplateCode       *string `json:"template_code"`
		Region             *string `json:"region"`
		SDKAppID           *string `json:"sdk_app_id"`
		AccessKeyID        *string `json:"access_key_id"`
		TemplateIncludeTTL *bool   `json:"template_include_ttl"`
		AccessKeySecret    string  `json:"access_key_secret"`
		TestPhone          string  `json:"test_phone"`
		TestReceipt        string  `json:"test_receipt"`
	}
	if err := decode(r, &in); err != nil {
		return service.SMSSettingsDraft{}, err
	}
	if in.Version == nil || in.Enabled == nil || in.Provider == nil || in.SignName == nil ||
		in.TemplateCode == nil || in.Region == nil || in.SDKAppID == nil || in.AccessKeyID == nil || in.TemplateIncludeTTL == nil {
		return service.SMSSettingsDraft{}, service.Fail("invalid_sms_settings", 400, "短信设置缺少必填字段")
	}
	return service.SMSSettingsDraft{
		Version:         *in.Version,
		AccessKeySecret: in.AccessKeySecret,
		TestPhone:       in.TestPhone,
		TestReceipt:     in.TestReceipt,
		SMSSettings: service.SMSSettings{
			SMSPolicy:          service.SMSPolicy{Enabled: *in.Enabled},
			Provider:           *in.Provider,
			SignName:           *in.SignName,
			TemplateCode:       *in.TemplateCode,
			Region:             *in.Region,
			SDKAppID:           *in.SDKAppID,
			AccessKeyID:        *in.AccessKeyID,
			TemplateIncludeTTL: *in.TemplateIncludeTTL,
		},
	}, nil
}
