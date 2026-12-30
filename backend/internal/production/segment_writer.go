package production

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

const (
	PromptProfileGeneric  = "generic"
	PromptProfileH3Native = "h3-native"
)

func normalizedPromptProfile(profile string) string {
	switch strings.TrimSpace(profile) {
	case PromptProfileH3Native:
		return PromptProfileH3Native
	default:
		return PromptProfileGeneric
	}
}

// SegmentWriterSystemPrompt 让文本模型把一个剧情段写成可直接投喂多镜头视频模型的完整视频提示词。
func SegmentWriterSystemPrompt() string {
	return "你是 AI 短剧的分镜导演兼表演指导，专门为多镜头视频生成模型撰写整段视频提示词。" +
		"从本段观众需要察觉的变化选择表演、机位与声音，保持角色和道具状态一致。" + writingSkillPolicy + "只输出可发送给视频模型的提示词正文。"
}

// WritingSkill 是用户选定的视频提示词写作技能：技能文件全文作为写作方法交给文本模型。
type WritingSkill struct {
	Name      string
	Path      string
	VersionID string
	Content   string
	Files     []WritingSkillFile
}

type WritingSkillFile struct {
	Path    string
	Content string
}

func (shot SegmentShot) ContinuityRecord() string {
	var record []string
	for _, field := range []struct{ label, text string }{
		{"场景", shot.Scene}, {"景别", shot.ShotSize}, {"运镜", shot.Camera}, {"起幅", shot.ImagePrompt}, {"动作", shot.Action}, {"运动或收势", shot.VideoPrompt},
	} {
		if value := strings.TrimSpace(field.text); value != "" {
			record = append(record, field.label+"："+value)
		}
	}
	if line := strings.TrimSpace(shot.Dialogue); line != "" {
		record = append(record, firstNonEmpty(shot.Speaker, "旁白")+"：“"+line+"”")
	}
	return strings.Join(record, "\n")
}

// SegmentWriterPrompt 给出写作格式与本段素材，时间码与台词以镜头表生成的素材稿为准。
func SegmentWriterPrompt(in SegmentPromptInput, previousEnding string, skill *WritingSkill) string {
	var b strings.Builder
	profile := normalizedPromptProfile(in.PromptProfile)
	draft := SegmentVideoPrompt(in)
	fmt.Fprintf(&b, "请根据本段素材稿撰写第 %d 段的视频提示词（全集共 %d 段）。\n\n", in.Index+1, in.Count)
	if in.MaxChars > 0 {
		fmt.Fprintf(&b, "【篇幅】正文最多 %d 个字符（含标点、空格与换行）。%s余量用于关键动作、机位和承接，合并重复的外貌与环境描写。\n\n", in.MaxChars, segmentLengthPriority(profile))
	}
	b.WriteString(writingSkillBlock(skill, segmentSkillInstruction(profile)))
	fmt.Fprintf(&b, "【表演与运镜】\n%s\n%s\n本段机位已由分镜定稿。运镜档位只调节已选运动的速度与幅度，固定镜保持原构图。\n\n", PerformanceRule(in.Performance), CameraMotionRule(in.CameraMotion))
	if in.CharsPerSecond > 0 {
		fmt.Fprintf(&b, "排镜的对白容量按每秒约%s字、句末余量%s秒估算。估值只供核对镜长，不抄入正文。停连、轻重、抢话和留白跟着本场意图走。\n", formatDecimal(in.CharsPerSecond), formatDecimal(float64(in.PauseMs)/1000))
	}
	available := make([]string, 0, len(in.References))
	var attachments []string
	for _, reference := range in.References {
		if reference.Label != "" {
			available = append(available, reference.Label)
		} else if reference.AttachmentOnly {
			attachments = append(attachments, reference.Name)
		}
	}
	b.WriteString(segmentReferenceRules(profile, available, attachments, in.H3PictureOffset))
	omitNarration := in.OmitNarrationDialogue || WritingSkillOmitsNarrationDialogue(skill)
	b.WriteString(segmentOutputContract(profile, omitNarration))
	if in.continuesToNextSegment() {
		b.WriteString("末镜须保留素材稿指定的收势时长与结束状态。收势计入镜内，若台词还在说，口型与声音持续到句末。\n")
	}
	if (profile == PromptProfileH3Native || skill != nil) && (!in.GenerateAudio || in.SoundMode == SoundSilent) {
		switch profile {
		case PromptProfileH3Native:
			b.WriteString("作品为静音出片：overall_soundscape 写 N/A，non_diegetic_music 写 N/A；正文不提屏幕文字或配乐。\n")
		default:
			b.WriteString("作品的静音设置优先，忽略写作技能里的语音生成、配音情绪和音色要求。\n")
		}
	}
	if ending := strings.TrimSpace(previousEnding); ending != "" {
		fmt.Fprintf(&b, "从上镜结束时的视线、动作和持物状态接戏，使用本段首镜定稿的机位。上镜台词仅供衔接。\n\n【上一段末镜的文字记录】\n%s\n", ending)
	}
	b.WriteString("\n【本段素材稿】\n" + draft + "\n")
	return b.String()
}

func segmentLengthPriority(profile string) string {
	switch normalizedPromptProfile(profile) {
	case PromptProfileH3Native:
		return "先给 H3 字段和镜头时间码留足篇幅，"
	default:
		return "先给段标题、参数行、每镜时间码、定稿台词与必要的资产引用留足篇幅。"
	}
}

func segmentSkillInstruction(profile string) string {
	switch normalizedPromptProfile(profile) {
	case PromptProfileH3Native:
		return "把适用的表演、调度和视频模型写法编译进 H3 原生字段。素材稿的段标题、参数行、【】镜块只作输入，不得出现在输出。"
	default:
		return "把适用的表演、调度和视频模型写法融入素材稿的既定镜头块。保留本段参数行、镜序和时间码，执行【输出格式】与【硬性规则】。"
	}
}

func segmentReferenceRules(profile string, available, attachments []string, pictureOffset int) string {
	switch normalizedPromptProfile(profile) {
	case PromptProfileH3Native:
		if len(attachments) > 0 {
			available = attachments
		}
		if len(available) == 0 && pictureOffset == 0 {
			return "【可发送参考图】本段不会附带参考图。用 T2VA 三字段，所有角色、道具和场景只依据文字设定，不得写 Picture N 或“参考图N”。\n\n"
		}
		var bindings []string
		if pictureOffset > 0 {
			bindings = append(bindings, "Picture 1 对应上一段尾帧")
		}
		for index, label := range available {
			bindings = append(bindings, fmt.Sprintf("%s 对应 Picture %d", label, index+1+pictureOffset))
		}
		return "【可发送参考图】本段只允许引用以下图片：" + strings.Join(bindings, "；") + "。其余素材按文字设定，不得补造 Picture 编号。\n\n"
	default:
		switch {
		case len(attachments) > 0:
			return fmt.Sprintf("【可发送参考图】随段附图的资产有%s。正文用资产名称、造型和可见特征指代，图片按普通附件发送，勿用写作技能示例中的图片编号。其余素材按文字设定使用。\n\n", strings.Join(attachments, "、"))
		case len(available) == 0:
			return "【可发送参考图】本段不会附带参考图。所有角色、道具和场景只能依据下方文字设定，不得写任何“参考图N”。\n\n"
		default:
			return fmt.Sprintf("【可发送参考图】本段只会附带%s。只有这些编号可以写成“参考图N”；没有编号的素材只能按文字设定使用，禁止补造编号。\n\n有图的素材在段内首次出现时写“名称（参考图N）”，角色重新入画、换造型、切近景或多人易混时也标明对应的“参考图N”，只用可发送编号。仅有文字设定的素材按文字写。\n", strings.Join(available, "、"))
		}
	}
}

// WritingSkillOmitsNarrationDialogue 读取技能 YAML frontmatter 中的 omit_narration_dialogue 开关。
// 任意改名、复制或替换技能均按该字段生效，不依赖技能名称。
func WritingSkillOmitsNarrationDialogue(skill *WritingSkill) bool {
	if skill == nil {
		return false
	}
	text := skill.Content
	if (strings.TrimSpace(text) == "" || strings.HasPrefix(strings.TrimSpace(text), "{writing-skill-")) && len(skill.Files) > 0 {
		text = skill.Files[0].Content
	}
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.TrimLeft(text, "\r\n \t")
	if !strings.HasPrefix(text, "---") {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return false
	}
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			break
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "omit_narration_dialogue") {
			continue
		}
		if hash := strings.Index(val, "#"); hash >= 0 {
			val = val[:hash]
		}
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		return strings.EqualFold(strings.TrimSpace(val), "true")
	}
	return false
}

func segmentOutputContract(profile string, omitNarration bool) string {
	switch normalizedPromptProfile(profile) {
	case PromptProfileH3Native:
		dialogueRule := "定稿台词和旁白逐字放进 <d>[Chinese] ...</d>；画外音保持画外；无词镜按动作执行。"
		if omitNarration {
			dialogueRule = "仅画内角色对白逐字放进 <d>[Chinese] ...</d>；旁白、心声及画外音留给后期配音，严禁写入 <d> 或让角色开口，保留对应镜长、正脸静默表演与环境音效。"
		}
		return `【输出格式】
只输出 H3 原生提示词，不输出中文导演稿。
本段有可发送参考图时，用 Ref2VA 六段式：
subject_definitions: ...
summary: ...
retention_analysis: ...
detailed_description: [Shot 1] ... [Shot 2] At 00:05.000, the shot cuts to ...
overall_soundscape: ...
non_diegetic_music: ...

本段没有可发送参考图时，用 T2VA 三字段：
integrated_multimodal_description: ...
overall_soundscape: ...
non_diegetic_music: ...

正文除台词外全部英文；中文只允许出现在 <d>[Chinese] ...</d> 内。
首镜不写时间戳；后续镜头用 At MM:SS.mmm, the shot cuts to ...

【硬性规则】
镜序、时间码、可见主体、机位和转场以素材稿为准，但只写进 H3 字段，不写中文段头、参数行或【起—止秒｜镜头名】。
` + dialogueRule + `
overall_soundscape 不含台词、不含配乐；无配乐写 non_diegetic_music: N/A。
正文不要提屏幕文字、配乐或声音开关。
画幅、时长、参考图数量由站内参数传入，不写进正文。
`
	default:
		extra := ""
		if omitNarration {
			extra = "\n旁白、心声及画外音留给后期配音，正文中不输出旁白或画外音台词，仅保留对应镜长、人物静默表演与画内角色对白。\n"
		}
		return extra + `【输出格式】
沿用素材稿的段标题，下一行逐字复制参数行。按需在段首交代共用的空间、光线、造型与声源。各镜以【起—止秒｜镜头名】开头。

【硬性规则】
分镜决定镜序、时间码、可见主体、机位和转场。首帧从素材稿给定的状态起拍，镜内动作连续完成，保持原分镜指定的切点。资产参考决定外观，逐镜动作决定登场、走位与持物归属。
定稿台词和旁白按说话人逐字留在原镜，按当下处境安排停连。遵循素材稿的声音模式与声源，画外音保持画外，跨场声画剪接留给后期。无词镜按已定的动作或环境变化执行。
保持作品画幅和世界设定，画风用于材质、布光与色彩。正文只写本段实际需要的内容。
`
	}
}

// SegmentCondenseSystemPrompt 让文本模型把超长的段视频提示词精简到视频模型的上限内，不改变内容结构。
func SegmentCondenseSystemPrompt() string {
	return "你是 AI 短剧的视频提示词编辑。你只做精简：在不改变镜头结构、台词与表演的前提下删去重复和冗余描述，" +
		"让提示词符合视频模型的字数上限。只输出精简后的提示词正文，不要任何解释、标题前缀或代码块。"
}

// SegmentCondensePrompt 要求把 text 精简到 maxChars 个字符以内。用于撰写结果超出视频模型提示词上限时的自动精简，
// 不做截断：截断会丢掉末尾镜头和台词。
func SegmentCondensePrompt(text string, maxChars int) string {
	actual := len([]rune(text))
	target := max(maxChars*9/10, 1)
	var b strings.Builder
	fmt.Fprintf(&b, "下面这段视频提示词共 %d 个字符，正文上限为 %d 个字符（含标点、空格与换行）。请精简到 %d 个字符左右，最多 %d 个字符。\n\n", actual, maxChars, target, maxChars)
	switch detectPromptProfile(text) {
	case PromptProfileH3Native:
		b.WriteString(`【必须保留】
1. 保留 H3 字段名与字段顺序：Ref2VA 六段式或 T2VA 三字段。
2. 保留 [Shot N] 和 At MM:SS.mmm, the shot cuts to ... 的镜头顺序与时间码。
3. 每句对白和旁白连同说话人逐字留在原镜头，保留 <d>[Chinese] 标签、Picture N 图槽和声音字段。
4. 保留 overall_soundscape 和 non_diegetic_music 的值；不要改回中文段头、参数行或【】镜块。

【优先删减】
1. 重复的画风、环境与质感修饰只留一处。
2. 合并段首背景说明与镜头块重复的站位、服装、外貌和光线描述，保留镜头内的变化。
3. 相同的音色与语气只交代一次。镜内同一动作的细分时码可并为连续表演，保留同步所需的具体时刻。

不要新增内容，不要改写剧情。
`)
	default:
		b.WriteString(`【必须保留】
1. 沿用原稿结构，原样保留段标题、参数行和各镜头块标题（含起止时间码），保持镜头数量与顺序。
2. 每句对白和旁白连同说话人逐字留在原镜头，保留原稿的声音模式、表演节拍和作品世界锚卡。
3. 保留段首背景说明里的起幅与承接，以及末镜已指定的收势时长和结束状态。
4. 保留资产名称、原稿使用的图片编号及其绑定对象。各镜沿用已定的出镜资产、机位、动作结果和切点。

【优先删减】
1. 重复的画风、环境与质感修饰只留一处。
2. 合并段首背景说明与镜头块重复的站位、服装、外貌和光线描述，保留镜头内的变化。
3. 相同的音色与语气只交代一次。镜内同一动作的细分时码可并为连续表演，保留同步所需的具体时刻。

不要新增内容，不要改写剧情。
`)
	}
	b.WriteString("\n<prompt>\n")
	b.WriteString(strings.TrimSpace(text))
	b.WriteString("\n</prompt>\n")
	return b.String()
}

func detectPromptProfile(text string) string {
	switch {
	case strings.Contains(text, "integrated_multimodal_description") || strings.Contains(text, "subject_definitions"):
		return PromptProfileH3Native
	default:
		return PromptProfileGeneric
	}
}

var referenceTokenPattern = regexp.MustCompile(`(?:@?参考图|@图片)\s*([0-9]+)`)

var (
	shotTimeHeader = regexp.MustCompile(`(?m)^[ \t]*【[0-9]+(?:\.[0-9]+)?\s*[—–-]\s*([0-9]+(?:\.[0-9]+)?)\s*秒\s*[｜|]`)
	h3CutTime      = regexp.MustCompile(`(?i)At\s+([0-9]{1,2}):([0-9]{2})\.([0-9]{3}),\s+the shot cuts to`)
)

func ConfirmedSegmentEditPoint(prompt string, plannedMs int64) int64 {
	if plannedMs <= 0 {
		return 0
	}
	headings := shotTimeHeader.FindAllStringSubmatch(prompt, -1)
	if len(headings) > 0 {
		end, err := strconv.ParseFloat(headings[len(headings)-1][1], 64)
		if err != nil || fmt.Sprintf("%05.2f", end) != segmentClock(plannedMs) {
			return 0
		}
		return plannedMs
	}
	cuts := h3CutTime.FindAllStringSubmatch(prompt, -1)
	if len(cuts) == 0 {
		return 0
	}
	last := cuts[len(cuts)-1]
	minutes, errMinutes := strconv.Atoi(last[1])
	seconds, errSeconds := strconv.Atoi(last[2])
	millis, errMillis := strconv.Atoi(last[3])
	if errMinutes != nil || errSeconds != nil || errMillis != nil {
		return 0
	}
	cutMs := int64(minutes*60*1000 + seconds*1000 + millis)
	if cutMs > 0 && cutMs < plannedMs {
		return plannedMs
	}
	return 0
}

// NormalizeReferenceTokens 把参考图引用统一写成“参考图N”：与系统追加的参考图说明逐字一致，视频模型才能把名称与图片对上。
func NormalizeReferenceTokens(text string) string {
	return referenceTokenPattern.ReplaceAllString(text, "参考图$1")
}

// RewriteReferenceTokens 一次替换引用，避免重排时先把 1 换成 2、再把新 2 错换为 1。
func RewriteReferenceTokens(text string, replacements map[string]string) string {
	return referenceTokenPattern.ReplaceAllStringFunc(text, func(token string) string {
		match := referenceTokenPattern.FindStringSubmatch(token)
		number, err := strconv.Atoi(match[1])
		if err != nil {
			return token
		}
		label := fmt.Sprintf("参考图%d", number)
		if replacement, exists := replacements[label]; exists {
			return replacement
		}
		return label
	})
}

// UnknownReferenceTokens 返回编号超出本段参考图数量（1..count）的引用，按出现顺序去重。
func UnknownReferenceTokens(text string, count int) []string {
	unknown := []string{}
	seen := map[string]bool{}
	for _, match := range referenceTokenPattern.FindAllStringSubmatch(text, -1) {
		number, err := strconv.Atoi(match[1])
		label := "参考图" + match[1]
		if (err == nil && number >= 1 && number <= count) || seen[label] {
			continue
		}
		seen[label] = true
		unknown = append(unknown, label)
	}
	return unknown
}

// CleanWrittenPrompt 去掉模型偶尔包裹的代码块与前后空白，并统一参考图引用写法。
func CleanWrittenPrompt(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		if index := strings.Index(text, "\n"); index >= 0 {
			text = text[index+1:]
		}
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	// 模型偶尔把格式说明里的“第一行：”一并输出。
	text = strings.TrimPrefix(strings.TrimSpace(text), "第一行：")
	// 部分通道会把 H3 台词标签的尖括号转成 HTML 实体。
	if PromptIsH3Native(text) {
		text = html.UnescapeString(text)
	}
	return NormalizeReferenceTokens(strings.TrimSpace(text))
}

var (
	h3DialogueBlock = regexp.MustCompile(`(?s)<d>.*?</d>`)
	h3HanRun        = regexp.MustCompile(`\p{Han}+`)
)

// PromptIsH3Native 判断提示词是否使用 H3 原生格式（T2VA 或 Ref2VA）。
func PromptIsH3Native(prompt string) bool {
	trimmed := strings.TrimSpace(prompt)
	return strings.HasPrefix(trimmed, "integrated_multimodal_description") || strings.HasPrefix(trimmed, "subject_definitions")
}

// PromptCJKOutsideDialogue 返回 H3 提示词正文中（<d> 台词标签之外）出现的中文片段，去重后最多 3 条。
func PromptCJKOutsideDialogue(prompt string) []string {
	body := h3DialogueBlock.ReplaceAllString(prompt, " ")
	seen := map[string]bool{}
	result := make([]string, 0, 3)
	for _, match := range h3HanRun.FindAllString(body, -1) {
		runes := []rune(strings.TrimSpace(match))
		if len(runes) == 0 {
			continue
		}
		if len(runes) > 12 {
			runes = runes[:12]
		}
		text := string(runes)
		if seen[text] {
			continue
		}
		seen[text] = true
		result = append(result, text)
		if len(result) == 3 {
			break
		}
	}
	return result
}
