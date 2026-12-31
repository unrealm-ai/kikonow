//go:build !device_demo

package app

import (
	"context"
	"database/sql"
	"net/http"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func mountDeviceBridge(context.Context, *http.ServeMux, *manager.Server, *sql.DB, *service.AuthService) {
}
