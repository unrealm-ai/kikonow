package service

import "context"

// ProjectExecution scopes admission and runtime capability evaluation to a
// specific Project. It is orthogonal to the principal/origin context carriers.
type ProjectExecution struct {
	ProjectID string
}

type projectExecutionKey struct{}

func WithProjectExecution(ctx context.Context, v ProjectExecution) context.Context {
	return context.WithValue(ctx, projectExecutionKey{}, v)
}

func ProjectExecutionFrom(ctx context.Context) (ProjectExecution, bool) {
	v, ok := ctx.Value(projectExecutionKey{}).(ProjectExecution)
	return v, ok && v.ProjectID != ""
}
