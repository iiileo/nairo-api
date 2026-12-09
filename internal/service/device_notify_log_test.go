package service

import "testing"

func TestExtractKeywordFromReason(t *testing.T) {
	cases := []struct {
		reason string
		want   string
	}{
		{"匹配成功：关键词「成功收款」，金额 ¥1.00", "成功收款"},
		{"步骤1：命中忽略词「提现」", "提现"},
		{"步骤2：未命中任一匹配关键词", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ExtractKeywordFromReason(tc.reason); got != tc.want {
			t.Fatalf("ExtractKeywordFromReason(%q) = %q, want %q", tc.reason, got, tc.want)
		}
	}
}
