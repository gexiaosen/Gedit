package comment

import (
	"strings"
	"testing"
)

func TestEditReplyUpdatesTextAndEditedTimestamp(t *testing.T) {
	th := &Thread{Replies: []Reply{{ID: "r1", Author: "我", At: 1, Text: "旧正文"}}}
	r, err := th.EditReply("r1", "我", "新正文")
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "新正文" {
		t.Fatalf("text = %q", r.Text)
	}
	if r.Edited == 0 {
		t.Fatal("Edited 时间戳未写入")
	}
	if th.Replies[0].Edited == 0 {
		t.Fatal("线程内回复的 Edited 未保留")
	}
}

func TestEditReplyRejectsBlankUnknownAndForeignAuthor(t *testing.T) {
	th := &Thread{Replies: []Reply{{ID: "r1", Author: "别人", At: 1, Text: "正文"}}}

	if _, err := th.EditReply("r1", "我", "   "); err == nil || !strings.Contains(err.Error(), "不能为空") {
		t.Fatalf("blank err = %v", err)
	}
	if _, err := th.EditReply("missing", "我", "x"); err == nil {
		t.Fatal("未知回复 id 应报错")
	}
	if _, err := th.EditReply("r1", "我", "x"); err == nil || !strings.Contains(err.Error(), "作者") {
		t.Fatalf("他人回复应拒绝: %v", err)
	}
	// Empty actor skips the author check, matching the CLI/GUI local-first flow.
	if _, err := th.EditReply("r1", "", "新正文"); err != nil {
		t.Fatalf("空 actor 应跳过作者核对: %v", err)
	}
}
