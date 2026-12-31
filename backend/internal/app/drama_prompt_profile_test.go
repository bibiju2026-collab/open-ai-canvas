package app

import (
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/production"
)

func TestSegmentVideoPromptProfileUsesOverride(t *testing.T) {
	fallback := DramaModelChoice{ModelKey: "minimax-h3", Label: "MiniMax H3"}
	segment := model.DramaSegment{VideoModelJSON: `{"channelId":"channel-1","modelKey":"seedance-2-0","label":"Seedance"}`}
	if got := videoPromptProfile(segmentVideoChoice(segment, fallback)); got != production.PromptProfileGeneric {
		t.Fatalf("分段选用 Seedance 时应保留 MYE 原有格式，得到 %q", got)
	}
	segment.VideoModelJSON = `{"channelId":"channel-2","modelKey":"2110357037929558018-standard","label":"MiniMax H3"}`
	if got := videoPromptProfile(segmentVideoChoice(segment, DramaModelChoice{ModelKey: "other-model"})); got != production.PromptProfileH3Native {
		t.Fatalf("分段选用 H3 时应使用原生格式，得到 %q", got)
	}
}

func TestH3SentPictureCount(t *testing.T) {
	r := DramaSegmentRequest{References: []DramaSegmentReference{{Sent: false}, {Sent: true}}, FirstFrameResourceID: "frame"}
	if r.h3PictureCount() != 1 {
		t.Fatal("独立首帧和未发送图片不能占号")
	}
	r.TailFrameAsReference = true
	if r.h3PictureCount() != 2 {
		t.Fatal("作为参考图发送的尾帧应占第一位")
	}
	svc, _ := newDramaTestService(t)
	proj := createTestDramaWithMedia(t, svc, DramaReviewEvery, DramaMediaManual).Project
	runDramaTicks(t, svc, proj.ID, 12)
	summary, _ := svc.DramaSummary("usr-drama", proj.ID)
	episodeID := summary.Episodes[0].ID
	shots := []model.DramaShot{
		{ID: newID(), ProjectID: proj.ID, EpisodeID: episodeID, Position: 0, SegmentIndex: 0, Speaker: "林冲", Dialogue: "你来了。", DurationMs: 4000},
	}
	if _, err := svc.repo.ApplyDramaScript(episodeID, nil, map[string]any{}, shots); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.repo.DramaSegments(episodeID)
	if err != nil || len(rows) == 0 {
		t.Fatalf("expected existing segment: %v len=%d", err, len(rows))
	}
	seg := rows[0]
	n := 1
	run := &dramaRun{s: svc, project: &proj}
	job := &model.DramaJob{ShotID: seg.ID, PayloadJSON: `{"revision":` + itoaForTest(seg.Revision) + `,"h3Pictures":1}`}
	task := &model.Task{ResultJSON: `{"text":"subject_definitions: Picture 2 is a traveler standing in the field."}`}
	if err := run.applySegmentPrompt(job, task); err == nil || !strings.Contains(err.Error(), "Picture 2") {
		t.Fatalf("仅有 %d 张图片时未拒绝越界引用: %v", n, err)
	}
}

func TestVideoPromptProfile(t *testing.T) {
	cases := []struct {
		label string
		key   string
		want  string
	}{
		{"MiniMax H3 · 多模态", "2110357037929558018-standard", production.PromptProfileH3Native},
		{"MiniMax H3 · 瞬映", "motion_transfer", production.PromptProfileH3Native},
		{"Seedance 2.0", "seedance-2-0", production.PromptProfileGeneric},
		{"Seedance 按秒计费", "seedance2.0-y", production.PromptProfileGeneric},
		{"名字含 h3 的非 H3 渠道", "vendor-h3-model", production.PromptProfileGeneric},
		{"其他视频模型", "other-model", production.PromptProfileGeneric},
	}
	for _, tc := range cases {
		settings := DramaSettings{}
		settings.Models.Video.Label = tc.label
		settings.Models.Video.ModelKey = tc.key
		if got := videoPromptProfile(settings.Models.Video); got != tc.want {
			t.Errorf("videoPromptProfile(%q, %q) = %q, want %q", tc.label, tc.key, got, tc.want)
		}
	}
}

func TestH3SubmissionPromptOmitsChineseHeader(t *testing.T) {
	req := DramaSegmentRequest{
		Header:                   "无背景音乐。\n【作品世界锚卡】\n中国宋代背景\n随附参考图：林冲",
		ReferenceAttachmentsOnly: true,
		FirstFrameResourceID:     "kf-1",
		References: []DramaSegmentReference{
			{Label: "参考图1", Name: "林冲", CastID: "c1", ResourceID: "r1", Sent: true},
		},
	}

	h3Body := "subject_definitions: <Subject 1> is Lin Chong from <Picture 1>.\nsummary: A quiet snowy night.\nretention_analysis: <Subject 1>: fully_preserved.\ndetailed_description: [Shot 1] Static wide shot.\noverall_soundscape: Wind blowing.\nnon_diegetic_music: N/A"
	metaH3 := map[string]any{}
	gotH3 := req.submissionPrompt(model.DramaSegment{VideoPrompt: h3Body}, metaH3)
	if gotH3 != h3Body {
		t.Fatalf("H3 submission prompt should omit Chinese header, got:\n%s", gotH3)
	}
	if strings.Contains(gotH3, "作品世界锚卡") || strings.Contains(gotH3, "无背景音乐") {
		t.Fatalf("H3 submission prompt leaked Chinese header: %s", gotH3)
	}
	if metaH3["videoStartFrameNodeId"] != "first-frame" {
		t.Fatalf("expected videoStartFrameNodeId=first-frame, got %v", metaH3["videoStartFrameNodeId"])
	}
	if _, ok := metaH3[dramaReferenceBindingsKey]; !ok {
		t.Fatalf("expected dramaReferenceBindings metadata to stay populated")
	}
	if _, ok := metaH3[dramaAttachmentHeaderKey]; ok {
		t.Fatalf("expected dramaAttachmentHeader to be omitted for H3 native body")
	}

	genericBody := "第1段视频《测试》\n镜头一：林冲站在雪地里。"
	metaGeneric := map[string]any{}
	gotGeneric := req.submissionPrompt(model.DramaSegment{VideoPrompt: genericBody}, metaGeneric)
	if !strings.Contains(gotGeneric, "无背景音乐") || !strings.Contains(gotGeneric, "作品世界锚卡") || !strings.Contains(gotGeneric, genericBody) {
		t.Fatalf("non-H3 prompt should preserve Chinese header, got:\n%s", gotGeneric)
	}
	if metaGeneric[dramaAttachmentHeaderKey] != req.Header {
		t.Fatalf("expected dramaAttachmentHeader preserved for non-H3 model")
	}
}

func TestApplySegmentPromptOmitNarrationDialogue(t *testing.T) {
	for _, tc := range []struct {
		name       string
		promptText string
		omit       bool
		wantStatus string
	}{
		{
			name:       "omit narration allows silent narration shot",
			omit:       true,
			promptText: "subject_definitions: <Subject 1> is Lin Chong from <Picture 1>.\ndetailed_description: [Shot 1] Lin Chong says: <d>[Chinese] 你来了。</d> [Shot 2] At 00:04.000, the shot cuts to a silent close-up of Lin Chong, lips closed.\noverall_soundscape: Wind.\nnon_diegetic_music: N/A",
			wantStatus: model.DramaMediaReady,
		},
		{
			name:       "omit narration still rejects missing character dialogue",
			omit:       true,
			promptText: "subject_definitions: <Subject 1> is Lin Chong from <Picture 1>.\ndetailed_description: [Shot 1] Silent wide shot. [Shot 2] At 00:04.000, the shot cuts to a silent close-up.\noverall_soundscape: Wind.\nnon_diegetic_music: N/A",
			wantStatus: model.DramaPromptConflict,
		},
		{
			name:       "default mode still rejects missing narration",
			omit:       false,
			promptText: "subject_definitions: <Subject 1> is Lin Chong from <Picture 1>.\ndetailed_description: [Shot 1] Lin Chong says: <d>[Chinese] 你来了。</d> [Shot 2] At 00:04.000, the shot cuts to a silent close-up.\noverall_soundscape: Wind.\nnon_diegetic_music: N/A",
			wantStatus: model.DramaPromptConflict,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newDramaTestService(t)
			proj := createTestDramaWithMedia(t, svc, DramaReviewEvery, DramaMediaManual).Project
			runDramaTicks(t, svc, proj.ID, 12)
			summary, _ := svc.DramaSummary("usr-drama", proj.ID)
			episodeID := summary.Episodes[0].ID
			shots := []model.DramaShot{
				{ID: newID(), ProjectID: proj.ID, EpisodeID: episodeID, Position: 0, SegmentIndex: 0, Speaker: "林冲", Dialogue: "你来了。", DurationMs: 4000},
				{ID: newID(), ProjectID: proj.ID, EpisodeID: episodeID, Position: 1, SegmentIndex: 0, Speaker: "旁白", Dialogue: "不知娘子如今过得可好。", DurationMs: 4000},
			}
			if _, err := svc.repo.ApplyDramaScript(episodeID, nil, map[string]any{}, shots); err != nil {
				t.Fatal(err)
			}
			rows, err := svc.repo.DramaSegments(episodeID)
			if err != nil || len(rows) == 0 {
				t.Fatalf("expected existing segment: %v len=%d", err, len(rows))
			}
			seg := rows[0]
			if _, err := svc.repo.UpdateDramaSegmentRevision(seg.ID, seg.Revision, map[string]any{"video_prompt_override": "", "prompt_status": model.DramaMediaRunning}); err != nil {
				t.Fatal(err)
			}
			updatedSeg, err := svc.repo.DramaSegment(proj.ID, seg.ID)
			if err != nil {
				t.Fatal(err)
			}
			payload := `{"revision":` + itoaForTest(updatedSeg.Revision) + `,"seconds":8}`
			if tc.omit {
				payload = `{"revision":` + itoaForTest(updatedSeg.Revision) + `,"seconds":8,"omitNarrationDialogue":true}`
			}
			run := &dramaRun{s: svc, project: &proj}
			job := &model.DramaJob{ShotID: seg.ID, PayloadJSON: payload}
			task := &model.Task{ResultJSON: `{"text":` + quoteJSONStringForTest(tc.promptText) + `}`}
			if err := run.applySegmentPrompt(job, task); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got, err := svc.repo.DramaSegment(proj.ID, seg.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.PromptStatus != tc.wantStatus {
				t.Fatalf("prompt_status = %q, want %q (error=%q)", got.PromptStatus, tc.wantStatus, got.PromptError)
			}
		})
	}
}

func itoaForTest(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func quoteJSONStringForTest(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return "\"" + s + "\""
}

func TestValidateSegmentPromptBodyOmitNarrationDialogue(t *testing.T) {
	profile := dramaVideoProfile{}
	screen := dramaVideoScreen{}
	shots := []production.SegmentShot{
		{Speaker: "林冲", Dialogue: "你来了。"},
		{Speaker: "旁白", Dialogue: "往后报个豹子头林冲，也就够了。"},
	}

	draftOmit := dramaSegmentDraft{input: production.SegmentPromptInput{Shots: shots, OmitNarrationDialogue: true}}
	req := DramaSegmentRequest{GenerateAudio: true}
	segOK := model.DramaSegment{VideoPrompt: "subject_definitions: <Subject 1>\ndetailed_description: [Shot 1] <Subject 1> (S1) says: <d>[Chinese] 你来了。</d> [Shot 2] At 00:04.000, silent close-up.\noverall_soundscape: Wind.\nnon_diegetic_music: N/A"}
	if err := validateSegmentPromptBody(DramaSettings{}, profile, draftOmit, segOK, &req, screen, false, 1); err != nil {
		t.Fatalf("omit narration should pass video validation when only narration is omitted: %v", err)
	}

	segMissingChar := model.DramaSegment{VideoPrompt: "subject_definitions: <Subject 1>\ndetailed_description: [Shot 1] Silent shot.\noverall_soundscape: Wind.\nnon_diegetic_music: N/A"}
	if err := validateSegmentPromptBody(DramaSettings{}, profile, draftOmit, segMissingChar, &req, screen, false, 1); err == nil {
		t.Fatal("omit narration must still reject missing character dialogue on video submission")
	}

	draftDefault := dramaSegmentDraft{input: production.SegmentPromptInput{Shots: shots, OmitNarrationDialogue: false}}
	if err := validateSegmentPromptBody(DramaSettings{}, profile, draftDefault, segOK, &req, screen, false, 1); err == nil {
		t.Fatal("default mode must still reject missing narration on video submission")
	}
}
