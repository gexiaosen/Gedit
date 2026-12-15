package comment

import (
	"strings"
	"testing"
)

func rangeBlocks() []Block {
	return []Block{
		{Text: "aaa bbb"},
		{Text: "ccc ddd"},
	}
}

func testRangeSpan() string {
	b := rangeBlocks()
	return strings.TrimSpace(b[0].Text[2:]) + b[1].Text[:3]
}

func rangeThread() Thread {
	quote := testRangeSpan()
	return Thread{
		ID:    "t-range",
		Quote: quote,
		Anchor: &Anchor{
			BlockIndex:  0,
			RangeStart:  2,
			RangeEnd:    7,
			QuoteHash:   HashQuote(normalize(quote)),
			StartBlock:  0,
			EndBlock:    1,
			StartOffset: 2,
			EndOffset:   3,
		},
		Replies: []Reply{{ID: "r1", Author: "我", At: 1, Text: "评论"}},
	}
}

func TestResolveMultiBlockRangeHit(t *testing.T) {
	th := rangeThread()
	res := th.Resolve(rangeBlocks())
	if res.Status != ResolveHit || !res.Found {
		t.Fatalf("resolve = %+v", res)
	}
	if res.Block != 0 || res.Start != 2 || res.End != 3 {
		t.Errorf("start = %d:%d-%d", res.Block, res.Start, res.End)
	}
	if res.EndBlock != 1 || res.EndOffset != 3 {
		t.Errorf("end = %d:%d", res.EndBlock, res.EndOffset)
	}
}

func TestResolveMultiBlockRangeOrphanAfterEdit(t *testing.T) {
	th := rangeThread()
	blocks := []Block{{Text: "完全不同的第一行"}, {Text: "完全不同的第二行"}}
	res := th.Resolve(blocks)
	if res.Status != ResolveOrphan || res.Found {
		t.Fatalf("resolve = %+v", res)
	}
}

func TestRangeAnchorXMLRoundtrip(t *testing.T) {
	th := rangeThread()
	xml := RenderThreads([]*Thread{&th})
	got, err := ParseThreads(xml)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Anchor == nil {
		t.Fatalf("threads = %v", got)
	}
	a := got[0].Anchor
	if a.StartBlock != 0 || a.EndBlock != 1 || a.StartOffset != 2 || a.EndOffset != 3 {
		t.Errorf("anchor = %+v", a)
	}
	if a.BlockIndex != 0 || a.RangeStart != 2 || a.RangeEnd != 7 {
		t.Errorf("legacy anchor = %+v", a)
	}
}

func TestApplyResolvedPreservesMultiBlock(t *testing.T) {
	th := rangeThread()
	res := th.Resolve(rangeBlocks())
	th.ApplyResolved(rangeBlocks(), res)
	if th.Anchor.EndBlock != 1 || th.Anchor.EndOffset != 3 {
		t.Errorf("anchor after apply = %+v", th.Anchor)
	}
	if th.Orphaned {
		t.Error("hit anchor must not be orphaned")
	}
}
