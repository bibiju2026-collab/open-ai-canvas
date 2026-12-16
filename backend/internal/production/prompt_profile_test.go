package production

import (
	"strings"
	"testing"
)

func TestSegmentWriterPromptProfiles(t *testing.T) {
	input := SegmentPromptInput{
		Count: 1,
		Shots: []SegmentShot{{DurationMs: 9000}},
		References: []SegmentReference{
			{Label: "参考图1", Kind: "character", Name: "甲"},
		},
	}

	input.PromptProfile = PromptProfileH3Native
	h3 := SegmentWriterPrompt(input, "", nil)
	for _, want := range []string{
		"subject_definitions",
		"integrated_multimodal_description",
		"At MM:SS.mmm, the shot cuts to",
		"overall_soundscape",
		"non_diegetic_music",
		"Picture 1",
	} {
		if !strings.Contains(h3, want) {
			t.Errorf("h3 prompt missing %q", want)
		}
	}
	if strings.Contains(h3, "沿用素材稿的段标题") {
		t.Error("h3 prompt must not ask for the Chinese segment header")
	}

	input.PromptProfile = PromptProfileGeneric
	generic := SegmentWriterPrompt(input, "", nil)
	if !strings.Contains(generic, "沿用素材稿的段标题") {
		t.Error("generic prompt should keep the legacy Chinese contract")
	}
}

func TestConfirmedSegmentEditPointH3(t *testing.T) {
	prompt := "detailed_description: [Shot 1] 甲走进门。 [Shot 2] At 00:05.000, the shot cuts to 乙抬头。"
	if got := ConfirmedSegmentEditPoint(prompt, 9000); got != 9000 {
		t.Fatalf("h3 edit point = %d, want 9000", got)
	}
	if got := ConfirmedSegmentEditPoint(prompt, 5000); got != 0 {
		t.Fatalf("h3 edit point with cut at planned end = %d, want 0", got)
	}
}

func TestPromptIsH3Native(t *testing.T) {
	if !PromptIsH3Native("integrated_multimodal_description:\nA man walks.") {
		t.Fatal("T2VA prompt should be H3 native")
	}
	if !PromptIsH3Native("\nsubject_definitions:\n<Subject 1>") {
		t.Fatal("Ref2VA prompt should be H3 native")
	}
	if PromptIsH3Native("第1段视频《测试》\n【00.00—04.50秒｜镜头一】") {
		t.Fatal("generic Chinese prompt should not be H3 native")
	}
}

func TestPromptCJKOutsideDialogue(t *testing.T) {
	if got := PromptCJKOutsideDialogue("integrated_multimodal_description:\nA man runs.\n<d>[Chinese] 老王说：快走。</d>"); len(got) != 0 {
		t.Fatalf("dialogue Chinese should be ignored, got %v", got)
	}
	got := PromptCJKOutsideDialogue("integrated_multimodal_description:\n杨磊 (S1) walks toward 老张.\n<d>[Chinese] 你好</d>")
	if len(got) != 2 || got[0] != "杨磊" || got[1] != "老张" {
		t.Fatalf("unexpected outsiders: %v", got)
	}
	ref := PromptCJKOutsideDialogue("subject_definitions:\n<Subject 1> 老张, a lean man.\n<Subject 2> <Picture 1>")
	if len(ref) != 1 || ref[0] != "老张" {
		t.Fatalf("unexpected Ref2VA outsiders: %v", ref)
	}
}

func TestH3PictureReferencesFollowSentImageOrder(t *testing.T) {
	input := SegmentPromptInput{PromptProfile: PromptProfileH3Native, H3PictureOffset: 1, Count: 1,
		Shots: []SegmentShot{{DurationMs: 5000}}, References: []SegmentReference{
			{Name: "甲", Kind: "character"},
			{Label: "参考图2", Name: "乙", Kind: "character"},
		}}
	prompt := SegmentWriterPrompt(input, "", nil)
	for _, expected := range []string{"Picture 1 对应上一段尾帧", "参考图2 对应 Picture 2"} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("H3 图片映射缺失 %q: %s", expected, prompt)
		}
	}
	if got := UnknownH3PictureReferences("subject_definitions: <Picture 1> <Picture 3> Picture 0 Picture 3", 2); len(got) != 2 || got[0] != "Picture 3" || got[1] != "Picture 0" {
		t.Fatalf("H3 图片越界检查失效: %v", got)
	}
	if got := UnknownH3PictureReferences("Picture 1", 0); len(got) != 1 {
		t.Fatalf("无图模式错误接受图片引用: %v", got)
	}
}

func TestCleanWrittenPromptUnescapesDialogueTags(t *testing.T) {
	got := CleanWrittenPrompt("```text\nintegrated_multimodal_description:\n&lt;d&gt;[Chinese] 走，带你看看。&lt;/d&gt;\n```")
	if !strings.Contains(got, "<d>[Chinese] 走，带你看看。</d>") {
		t.Fatalf("dialogue tags not unescaped: %q", got)
	}
}
