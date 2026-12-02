package aistudio

import (
	"slices"
	"strings"
	"testing"
)

// userTurn 返回只有一段文本的 user 轮
func userTurn(text string) []Content {
	return []Content{{Role: RoleUser, Parts: []Part{{Text: text}}}}
}

// mustRule 返回一条查找替换规则，编译失败时终止测试
func mustRule(t *testing.T, pattern, replacement string, literal bool) SystemPromptRule {
	t.Helper()
	rule, err := NewSystemPromptRule(pattern, replacement, literal)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

// wholeReplace 返回把整段系统提示替换为 text 的替换方式配置
func wholeReplace(t *testing.T, text string) SystemPrompt {
	t.Helper()
	return SystemPrompt{Mode: SystemPromptReplace, Rules: []SystemPromptRule{mustRule(t, `(?s)^.*$`, text, false)}}
}

// TestSystemPromptModes 核对三种合并方式：前置与后置时配置的文字单独成段并与客户端系统提示隔一个空行，替换时按规则改写客户端系统提示，整段替换为空时没有系统指令，没有规则时不改动
func TestSystemPromptModes(t *testing.T) {
	client := []string{"Answer in English.", " Keep it short."}
	for _, test := range []struct {
		name   string
		prompt SystemPrompt
		want   []string
	}{
		{"prepend", SystemPrompt{Mode: SystemPromptPrepend, Text: "项目规则：使用 Go。"}, []string{"项目规则：使用 Go。\n\n", "Answer in English.", " Keep it short."}},
		{"append", SystemPrompt{Mode: SystemPromptAppend, Text: "项目规则：使用 Go。"}, []string{"Answer in English.", " Keep it short.", "\n\n项目规则：使用 Go。"}},
		{"replace whole", wholeReplace(t, "项目规则：使用 Go。"), []string{"项目规则：使用 Go。"}},
		{"replace whole with empty text", wholeReplace(t, ""), nil},
		{"replace without rules", SystemPrompt{Mode: SystemPromptReplace}, client},
		{"prepend with empty text", SystemPrompt{Mode: SystemPromptPrepend}, client},
		{"zero value", SystemPrompt{}, client},
	} {
		system, _ := normalizeTurns(slices.Clone(client), userTurn("hi"), false, "", test.prompt)
		if !slices.Equal(system, test.want) {
			t.Errorf("%s: system = %q, want %q", test.name, system, test.want)
		}
	}
}

// TestSystemPromptWithoutClientSystem 核对客户端没有系统提示时前置、后置与整段替换都以配置的文字作为系统指令，没有对话内容时与客户端系统提示一样作为 user 轮
func TestSystemPromptWithoutClientSystem(t *testing.T) {
	for _, prompt := range []SystemPrompt{
		{Mode: SystemPromptPrepend, Text: "你是代码审查员。"},
		{Mode: SystemPromptAppend, Text: "你是代码审查员。"},
		wholeReplace(t, "你是代码审查员。"),
	} {
		system, contents := normalizeTurns(nil, userTurn("hi"), false, "", prompt)
		if !slices.Equal(system, []string{"你是代码审查员。"}) || len(contents) != 1 {
			t.Errorf("%s: system = %q, contents = %#v", prompt.Mode, system, contents)
		}
		system, contents = normalizeTurns(nil, nil, false, "", prompt)
		if system != nil || len(contents) != 1 || contents[0].Parts[0].Text != "你是代码审查员。" {
			t.Errorf("%s without contents: system = %q, contents = %#v", prompt.Mode, system, contents)
		}
	}
}

// TestSystemPromptReplaceRules 核对替换规则按顺序在 clientSystem 删句后的客户端系统提示全文上套用：正则展开捕获组，纯文本不按正则解释、不展开 $，能匹配跨段的文字并合成一段，没有改动时原样保留各段，全部删去时没有系统指令
func TestSystemPromptReplaceRules(t *testing.T) {
	client := []string{"Reply as Example Bot for Example Labs.", " Use (tabs).", " Model: claude-x."}
	if got := clientSystem(slices.Clone(client)); !slices.Equal(got, client) {
		t.Fatalf("clientSystem 不应改动测试用的系统提示，测试前提不成立: %q", got)
	}
	for _, test := range []struct {
		name  string
		rules []SystemPromptRule
		want  []string
	}{
		{"regex with captures", []SystemPromptRule{mustRule(t, `(?i)reply as (\w+) bot`, "Reply as ${1} Assistant", false)}, []string{"Reply as Example Assistant for Example Labs. Use (tabs). Model: claude-x."}},
		{"literal keeps metacharacters", []SystemPromptRule{mustRule(t, "(tabs)", "spaces", true)}, []string{"Reply as Example Bot for Example Labs. Use spaces. Model: claude-x."}},
		{"literal does not expand $", []SystemPromptRule{mustRule(t, "Example Labs", "$1 Corp", true)}, []string{"Reply as Example Bot for $1 Corp. Use (tabs). Model: claude-x."}},
		{"rules apply in order", []SystemPromptRule{mustRule(t, "Example", "Gemini", true), mustRule(t, `Gemini Bot`, "Gemini CLI", false), mustRule(t, `Model: \S+`, "", false)}, []string{"Reply as Gemini CLI for Gemini Labs. Use (tabs). "}},
		{"match across segments", []SystemPromptRule{mustRule(t, `Labs\. Use`, "Labs. Always use", false)}, []string{"Reply as Example Bot for Example Labs. Always use (tabs). Model: claude-x."}},
		{"no change keeps segments", []SystemPromptRule{mustRule(t, "Codex", "Gemini", true)}, client},
		{"delete everything", []SystemPromptRule{mustRule(t, `(?s).*`, "", false)}, nil},
	} {
		system, _ := normalizeTurns(slices.Clone(client), userTurn("hi"), false, "", SystemPrompt{Mode: SystemPromptReplace, Rules: test.rules})
		if !slices.Equal(system, test.want) {
			t.Errorf("%s: system = %q, want %q", test.name, system, test.want)
		}
	}
	if _, err := NewSystemPromptRule("(?<=a)b", "", false); err == nil {
		t.Error("RE2 不支持的正则应编译失败")
	}
}

// TestSystemPromptAfterClientSystem 核对配置的文字在 clientSystem 删句之后并入：配置文字中的身份句与客户端特征句原样保留，客户端系统提示中的同一句照常删去
func TestSystemPromptAfterClientSystem(t *testing.T) {
	configured := "You are a helpful coding assistant built by Example Labs. You are Claude Code, a tool for tests."
	client := []string{"You are a helpful coding assistant built by Example Labs. Prefer tabs."}
	for _, mode := range []SystemPromptMode{SystemPromptPrepend, SystemPromptAppend} {
		system, _ := normalizeTurns(slices.Clone(client), userTurn("hi"), false, "", SystemPrompt{Mode: mode, Text: configured})
		text := SystemText(system)
		if strings.Count(text, "built by Example Labs") != 1 || !strings.Contains(text, configured) || !strings.Contains(text, "Prefer tabs.") {
			t.Errorf("%s: system = %q", mode, text)
		}
	}
	system, _ := normalizeTurns(slices.Clone(client), userTurn("hi"), false, "", wholeReplace(t, configured))
	if !slices.Equal(system, []string{configured}) {
		t.Errorf("replace: system = %q", system)
	}
	if got := clientSystem([]string{configured}); len(got) != 0 {
		t.Fatalf("clientSystem 应删去配置文字中的这两句，测试前提不成立: %q", got)
	}
}

// TestSystemPromptLookup 核对查找顺序：精确 ID 先查变体型号再查基础模型，都没有时取除 * 外字符最多的通配项，一样多时取键按字典序在前的项
func TestSystemPromptLookup(t *testing.T) {
	prompts := NewSystemPrompts(map[string]SystemPrompt{
		"gemini-4-pro":         {Text: "pro"},
		"gemini-4-pro-search":  {Text: "pro search"},
		"gemini-4-*":           {Text: "gemini 4"},
		"gemini-4-*-search":    {Text: "gemini 4 search"},
		"gemini-4-flash-build": {Text: "flash build"},
		"models/gemini-3-pro ": {Text: "gemini 3 pro"},
		"*":                    {Text: "all"},
		"tie-a*c":              {Text: "a*c"},
		"tie-ab*":              {Text: "ab*"},
	})
	for _, test := range []struct {
		model  string
		search bool
		want   string
	}{
		{"gemini-4-pro", false, "pro"},
		{"models/gemini-4-pro", false, "pro"},
		{"gemini-4-pro", true, "pro search"},
		{"gemini-4-flash", false, "gemini 4"},
		{"gemini-4-flash", true, "gemini 4 search"},
		{"gemini-4-flash-build", false, "flash build"},
		{"gemini-4-pro-build", false, "pro"},
		{"gemini-4-ultra-build", false, "gemini 4"},
		{"gemini-3-pro", false, "gemini 3 pro"},
		{"gemini-3-pro", true, "gemini 3 pro"},
		{"gemini-3-pro-build", false, "gemini 3 pro"},
		{"gemini-3-flash", true, "all"},
		{"tie-abc", false, "a*c"},
	} {
		prompt, ok := prompts.Lookup(test.model, test.search)
		if !ok || prompt.Text != test.want {
			t.Errorf("Lookup(%q, %v) = %q, %v, want %q", test.model, test.search, prompt.Text, ok, test.want)
		}
	}
	if _, ok := NewSystemPrompts(map[string]SystemPrompt{"gemini-4-pro": {Text: "pro"}}).Lookup("gemini-4-flash", true); ok {
		t.Error("没有匹配项时 Lookup 应返回 false")
	}
	if _, ok := (SystemPrompts{}).Lookup("gemini-4-pro", false); ok {
		t.Error("零值 SystemPrompts 应没有配置")
	}
}

// TestSystemPromptEmptyExactShadowsWildcard 核对文字为空的精确项也参与匹配，让该模型不套用通配项
func TestSystemPromptEmptyExactShadowsWildcard(t *testing.T) {
	prompts := NewSystemPrompts(map[string]SystemPrompt{"*": {Text: "all"}, "gemini-4-pro": {Mode: SystemPromptPrepend}})
	prompt, ok := prompts.Lookup("gemini-4-pro", false)
	if !ok || prompt.Text != "" {
		t.Fatalf("Lookup = %+v, %v", prompt, ok)
	}
	system, _ := normalizeTurns([]string{"client"}, userTurn("hi"), false, "", prompt)
	if !slices.Equal(system, []string{"client"}) {
		t.Fatalf("system = %q", system)
	}
}

// TestWildcardMatch 核对 * 匹配任意长度的字符，其余字符按原样比较
func TestWildcardMatch(t *testing.T) {
	for _, test := range []struct {
		pattern, value string
		want           bool
	}{
		{"*", "", true},
		{"*", "gemini-4-pro", true},
		{"gemini-*", "gemini-", true},
		{"gemini-*", "gemma-3", false},
		{"*-search", "gemini-4-pro-search", true},
		{"*-search", "gemini-4-pro", false},
		{"gemini-*-pro*", "gemini-4-pro-build", true},
		{"a*a", "a", false},
		{"a*b*c", "abxc", true},
		{"a*b*c", "acb", false},
	} {
		if got := wildcardMatch(test.pattern, test.value); got != test.want {
			t.Errorf("wildcardMatch(%q, %q) = %v, want %v", test.pattern, test.value, got, test.want)
		}
	}
}

// TestCountTokensSystemMatchesGenerate 核对 CountTokens 与 Generate 对同一请求得到相同的系统指令，包括搜索型号、-build 型号与三种合并方式
func TestCountTokensSystemMatchesGenerate(t *testing.T) {
	opts := RequestOptions{
		ContinuationRewrite: true,
		ContinuationPrompt:  "Continue.",
		SystemPrompts: NewSystemPrompts(map[string]SystemPrompt{
			"gemini-4-pro":        {Mode: SystemPromptPrepend, Text: "pro rules"},
			"gemini-4-pro-search": {Mode: SystemPromptAppend, Text: "search rules"},
			"gemini-4-*":          {Mode: SystemPromptReplace, Rules: []SystemPromptRule{mustRule(t, `Be (\w+)\.`, "Be $1 and precise.", false)}},
		}),
	}
	service := &PooledService{}
	for _, test := range []struct {
		model  string
		search bool
		want   string
	}{
		{"gemini-4-pro", false, "pro rules\n\nBe concise."},
		{"gemini-4-pro", true, "Be concise.\n\nsearch rules"},
		{"gemini-4-pro-build", false, "pro rules\n\nBe concise."},
		{"gemini-4-flash", false, "Be concise and precise."},
		{"gemini-3-pro", false, "Be concise."},
	} {
		system := []string{"You are a coding agent running in the Codex CLI. Be concise."}
		generated, _ := service.generateTurnsWith(GenerateRequest{Model: test.model, System: slices.Clone(system), Contents: userTurn("hi"), SearchAlias: test.search}, opts)
		counted := countTurns(TokenCountRequest{Model: test.model, System: slices.Clone(system), Contents: userTurn("hi"), SearchAlias: test.search}, test.model, opts)
		if !slices.Equal(generated, counted.System) {
			t.Errorf("%s search=%v: generate = %q, count = %q", test.model, test.search, generated, counted.System)
		}
		if got := SystemText(counted.System); got != test.want {
			t.Errorf("%s search=%v: system = %q, want %q", test.model, test.search, got, test.want)
		}
	}
}

// TestResolveSearchGenerateRequestMarksAlias 核对解析搜索型号时保留思考后缀并标记 SearchAlias，普通型号不标记
func TestResolveSearchGenerateRequestMarksAlias(t *testing.T) {
	request := ResolveSearchGenerateRequest(GenerateRequest{Model: "gemini-4-pro-search(high)"}, true, false)
	if request.Model != "gemini-4-pro(high)" || !request.SearchAlias || request.Tools.GoogleSearch == nil {
		t.Fatalf("request = %+v", request)
	}
	if request := ResolveSearchGenerateRequest(GenerateRequest{Model: "gemini-4-pro"}, true, true); request.SearchAlias {
		t.Fatalf("GOOGLE_SEARCH 开启时普通型号不应标记 SearchAlias: %+v", request)
	}
}

// TestSystemPromptReachesAssistantInstructions 核对 -build 型号套用基础模型的配置，配置的文字作为系统提示写进写代码助手的自定义指令，接在服务的工作区工具禁止说明之后，替换时不含客户端系统提示
func TestSystemPromptReachesAssistantInstructions(t *testing.T) {
	opts := RequestOptions{SystemPrompts: NewSystemPrompts(map[string]SystemPrompt{"gemini-4-pro": wholeReplace(t, "你是 Go 代码审查员。")})}
	system, contents := (&PooledService{}).generateTurnsWith(GenerateRequest{Model: "gemini-4-pro-build", System: []string{"client rules"}, Contents: userTurn("hi")}, opts)
	request, _, err := assistantToolPrompt(GenerateRequest{Model: "gemini-4-pro-build", System: system, Contents: contents}, 0, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	instructions := SystemText(request.System)
	if !strings.HasPrefix(instructions, "The tools listed earlier in your instructions") || !strings.HasSuffix(instructions, "\n\n你是 Go 代码审查员。") || strings.Contains(instructions, "client rules") {
		t.Fatalf("instructions = %q", instructions)
	}
}

// TestClientPromptRules 核对客户端规则只对系统提示原文含识别文字的请求套用，识别不区分大小写且不受 clientSystem 删句影响；规则在并入按模型系统提示词之前改写客户端系统提示，不改写配置的文字，不同模型可以并入不同的文字；没有客户端系统提示时不套用
func TestClientPromptRules(t *testing.T) {
	opts := RequestOptions{
		SystemPrompts: NewSystemPrompts(map[string]SystemPrompt{
			"gemini-4-pro":   {Mode: SystemPromptPrepend, Text: "<identity>pro</identity>"},
			"gemini-4-flash": {Mode: SystemPromptAppend, Text: "flash"},
		}),
		ClientPrompts: []ClientPrompt{
			NewClientPrompt("You are OpenCode", []SystemPromptRule{mustRule(t, "Be concise.", "Be brief.", true)}),
			NewClientPrompt("running in Example IDE", []SystemPromptRule{mustRule(t, `(?s)<identity>.*?</identity>\n`, "", false)}),
			NewClientPrompt("", []SystemPromptRule{mustRule(t, `(?s)^.*$`, "${0}!", false)}),
		},
	}
	ide := []string{"<identity>\nYou help, Running in example IDE.\n</identity>\n", "Be concise."}
	for _, test := range []struct {
		name, model string
		client      []string
		want        string
	}{
		{"model text takes the place of the removed block", "gemini-4-pro", ide, "<identity>pro</identity>\n\nBe concise.!"},
		{"another model uses the same client rules", "gemini-4-flash", ide, "Be concise.!\n\nflash"},
		{"model without an entry", "gemini-3-pro", ide, "Be concise.!"},
		{"client found by a sentence that is removed", "gemini-3-pro", []string{"You are OpenCode, a tool. Be concise."}, "Be brief.!"},
		{"other clients", "gemini-3-pro", []string{"<identity>\nkeep\n</identity>\nBe concise."}, "<identity>\nkeep\n</identity>\nBe concise.!"},
		{"no client system prompt", "gemini-4-pro", nil, "<identity>pro</identity>"},
	} {
		system, _ := (&PooledService{}).generateTurnsWith(GenerateRequest{Model: test.model, System: slices.Clone(test.client), Contents: userTurn("hi")}, opts)
		if text := SystemText(system); text != test.want {
			t.Errorf("%s: system = %q, want %q", test.name, text, test.want)
		}
	}
}
