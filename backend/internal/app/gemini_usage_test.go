package app

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestGeminiThoughtTokenUsage(t *testing.T) {
	for _, tc := range []struct {
		name, capability, metadata string
		want                       int64
	}{
		{"separate", "text", `"candidatesTokenCount":8,"thoughtsTokenCount":37,"totalTokenCount":90`, 45},
		{"already included", "text", `"candidatesTokenCount":45,"thoughtsTokenCount":37,"totalTokenCount":90`, 45},
		{"missing total", "text", `"candidatesTokenCount":8,"thoughtsTokenCount":37`, 45},
		{"image unchanged", "image", `"candidatesTokenCount":8,"thoughtsTokenCount":37,"totalTokenCount":90`, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := model.ApiCallLog{Capability: tc.capability}
			(&Service{}).EnrichAPICallLog(&l, []byte(`{"usageMetadata":{"promptTokenCount":45,`+tc.metadata+`}}`))
			if !l.UsageAvailable || l.InputTokens != 45 || l.OutputTokens != tc.want {
				t.Fatalf("usage available=%t input=%d output=%d, want output=%d", l.UsageAvailable, l.InputTokens, l.OutputTokens, tc.want)
			}
		})
	}
}
