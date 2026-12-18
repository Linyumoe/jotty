package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func TestScanTagsAndCleanMovesTagsOutOfText(t *testing.T) {
	clean, tags := ScanTagsAndClean("今天 #生活 很开心，也想 #工作 和 #生活")
	if clean != "今天 很开心，也想 和" {
		t.Errorf("clean = %q", clean)
	}
	if !reflect.DeepEqual(tags, []string{"生活", "工作"}) {
		t.Errorf("tags = %#v", tags)
	}

	// Tag-only lines disappear and excess blank lines collapse.
	clean, tags = ScanTagsAndClean("第一行\n#only\n\n第二行")
	if clean != "第一行\n\n第二行" {
		t.Errorf("tag-only line clean = %q", clean)
	}
	if !reflect.DeepEqual(tags, []string{"only"}) {
		t.Errorf("tag-only tags = %#v", tags)
	}

	// Case-insensitive dedupe keeps the first spelling.
	clean, tags = ScanTagsAndClean("#Alpha #alpha #BETA")
	if clean != "" || !reflect.DeepEqual(tags, []string{"Alpha", "BETA"}) {
		t.Errorf("dedupe clean=%q tags=%#v", clean, tags)
	}
}

func TestScanTagsAndCleanPreservesCode(t *testing.T) {
	content := "```\n#insidetag\n```\n正文 #real\n`行内 #code` 结尾"
	clean, tags := ScanTagsAndClean(content)
	if !reflect.DeepEqual(tags, []string{"real"}) {
		t.Errorf("tags = %#v", tags)
	}
	for _, keep := range []string{"#insidetag", "`行内 #code`"} {
		if !strings.Contains(clean, keep) {
			t.Errorf("code token %q was stripped: %q", keep, clean)
		}
	}
	if strings.Contains(clean, "#real") {
		t.Errorf("free-text tag survived in content: %q", clean)
	}

	// Plain text without tags is returned unchanged.
	plain := "没有标签的普通文字\n第二行"
	clean, tags = ScanTagsAndClean(plain)
	if clean != plain || len(tags) != 0 {
		t.Errorf("plain text changed: clean=%q tags=%#v", clean, tags)
	}
}

func TestNormalizeTags(t *testing.T) {
	tags, invalid := NormalizeTags([]string{" #Go ", "go", "生活", "bad!", "", "a/b-c_d"})
	if !reflect.DeepEqual(tags, []string{"Go", "生活", "a/b-c_d"}) {
		t.Errorf("tags = %#v", tags)
	}
	if !reflect.DeepEqual(invalid, []string{"bad!"}) {
		t.Errorf("invalid = %#v", invalid)
	}
	long := make([]byte, 31)
	for i := range long {
		long[i] = 'x'
	}
	if _, ok := NormalizeTag(string(long)); ok {
		t.Error("31-char tag must be rejected")
	}
}

func TestCleanContentAndMergeTags(t *testing.T) {
	clean, tags := CleanContentAndMergeTags("#inline 正文", []string{"explicit", "#Inline", "extra"})
	if clean != "正文" {
		t.Errorf("clean = %q", clean)
	}
	if !reflect.DeepEqual(tags, []string{"explicit", "Inline", "extra"}) {
		t.Errorf("tags = %#v", tags)
	}

	// Total kept tags never exceed MaxTagsPerMemo.
	explicit := []string{"t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8", "t9", "t10"}
	_, merged := CleanContentAndMergeTags("正文 #overflow1 #overflow2", explicit)
	if len(merged) != MaxTagsPerMemo || merged[len(merged)-1] != "t10" {
		t.Errorf("merged = %#v", merged)
	}

	// Empty inputs produce non-nil empty slices for JSON encoding.
	_, empty := CleanContentAndMergeTags("", nil)
	if empty == nil || len(empty) != 0 {
		t.Errorf("empty tags = %#v", empty)
	}
}
