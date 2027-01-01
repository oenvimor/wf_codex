package codex

import (
	"context"
	"log"
	"time"

	"wf_common/trace"
)

// ModelListRequest 查询当前 Codex 配置下可在模型选择器中展示的模型。
type ModelListRequest struct {
	Cursor string `json:"cursor,omitempty"`
}

type ModelListResponse struct {
	Data       []Model `json:"data"`
	NextCursor *string `json:"nextCursor"`
}

type Model struct {
	ID                        string                  `json:"id"`
	Model                     string                  `json:"model"`
	DisplayName               string                  `json:"displayName"`
	Description               string                  `json:"description"`
	IsDefault                 bool                    `json:"isDefault"`
	DefaultReasoningEffort    string                  `json:"defaultReasoningEffort"`
	SupportedReasoningEfforts []ReasoningEffortOption `json:"supportedReasoningEfforts"`
}

type ReasoningEffortOption struct {
	ReasoningEffort string `json:"reasoningEffort"`
	Description     string `json:"description"`
}

func (c *Service) ListModels(ctx context.Context, req ModelListRequest) (result ModelListResponse, err error) {
	ctx, traceID := trace.Ensure(ctx)
	started := time.Now()
	defer func() {
		log.Printf("trace_id=%s Codex model/list count=%d duration=%s error=%v", traceID, len(result.Data), time.Since(started), err)
	}()
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	err = c.call(ctx, "model/list", req, &result)
	return result, err
}
