package channel

import (
	"context"
	"errors"
	"log/slog"
)

// Keep the existing public error string; only the worker log consumes these
// structured diagnostics. No request data, response body or raw error is kept.
type wecomHistoryError struct {
	code, step, reason, providerLayer string
	httpStatus                        int
	providerCode                      *int
}

func (e wecomHistoryError) Error() string { return e.code }

func logWecomHistoryFailure(ctx context.Context, logger *slog.Logger, operation, jobID, bindingID string, err error) {
	if logger == nil {
		logger = slog.Default()
	}
	fields := []any{"event", "wecom.history_failed", "provider", "wecom", "operation", operation,
		"job_id", traceID(jobID), "binding_id", traceID(bindingID)}
	if failure, ok := errors.AsType[wecomHistoryError](err); ok {
		fields = append(fields, "error_code", failure.code, "step", failure.step)
		if failure.reason != "" {
			fields = append(fields, "reason", failure.reason)
		}
		if failure.httpStatus != 0 {
			fields = append(fields, "http_status", failure.httpStatus)
		}
		if failure.providerCode != nil {
			fields = append(fields, "provider_error_code", *failure.providerCode, "provider_error_layer", failure.providerLayer)
		}
	} else {
		// A transport/authorization dependency could include sensitive values.
		// Do not log arbitrary err.Error().
		fields = append(fields, "error_code", "wecom_history_unavailable", "step", "dependency")
	}
	logger.WarnContext(ctx, "Wecom history operation failed", fields...)
}
