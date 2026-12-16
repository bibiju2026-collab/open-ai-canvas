package production

import (
	"regexp"
	"strconv"
)

var h3PictureReference = regexp.MustCompile(`(?i)\bPicture\s+([0-9]+)\b`)

// UnknownH3PictureReferences 按发送清单核对 H3 图号，跳过对白中提到的图片。
func UnknownH3PictureReferences(prompt string, count int) []string {
	unknown := []string{}
	seen := map[string]bool{}
	for _, match := range h3PictureReference.FindAllStringSubmatch(h3DialogueBlock.ReplaceAllString(prompt, " "), -1) {
		number, err := strconv.Atoi(match[1])
		label := "Picture " + match[1]
		if err == nil && number >= 1 && number <= count || seen[label] {
			continue
		}
		seen[label] = true
		unknown = append(unknown, label)
	}
	return unknown
}
