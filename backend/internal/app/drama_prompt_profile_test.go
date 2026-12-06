package app

import (
	"testing"

	"yingce/backend/internal/production"
)

func TestVideoPromptProfile(t *testing.T) {
	cases := []struct {
		label string
		key   string
		want  string
	}{
		{"MiniMax H3 · 多模态", "2110357037929558018-standard", production.PromptProfileH3Native},
		{"MiniMax H3 · 瞬映", "motion_transfer", production.PromptProfileH3Native},
		{"Seedance 2.0", "seedance-2-0", production.PromptProfileSeedance},
		{"Seedance 按秒计费", "seedance2.0-y", production.PromptProfileSeedance},
		{"名字含 h3 的非 H3 渠道", "vendor-h3-model", production.PromptProfileGeneric},
		{"其他视频模型", "other-model", production.PromptProfileGeneric},
	}
	for _, tc := range cases {
		settings := DramaSettings{}
		settings.Models.Video.Label = tc.label
		settings.Models.Video.ModelKey = tc.key
		if got := settings.videoPromptProfile(); got != tc.want {
			t.Errorf("videoPromptProfile(%q, %q) = %q, want %q", tc.label, tc.key, got, tc.want)
		}
	}
}
