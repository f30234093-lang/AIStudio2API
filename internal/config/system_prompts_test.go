package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestParseModelSystemPrompts 核对键去掉 models/ 前缀、mode 省略时为 prepend 且不区分大小写、前置与后置的文字去掉首尾空白，替换方式的规则原样保留；格式不符、键为空或重复、未知 mode、前置或后置写 rules、替换同时写 text 与 rules、pattern 为空与正则无效时报错
func TestParseModelSystemPrompts(t *testing.T) {
	prompts, err := ParseModelSystemPrompts(`{"models/gemini-4-pro": {"text": "  你是代码审查员。\n只用中文。  "}, "gemini-4-*": {"mode": "Replace", "rules": [{"pattern": "(?i)you are (\\w+)", "replacement": " I am $1 "}, {"pattern": "a.b", "replacement": "", "literal": true}]}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]ModelSystemPrompt{
		"gemini-4-pro": {Mode: "prepend", Text: "你是代码审查员。\n只用中文。"},
		"gemini-4-*": {Mode: "replace", Rules: []ModelSystemPromptRule{
			{Pattern: `(?i)you are (\w+)`, Replacement: " I am $1 "},
			{Pattern: "a.b", Literal: true},
		}},
	}
	if !reflect.DeepEqual(prompts, want) {
		t.Fatalf("prompts = %#v", prompts)
	}
	if prompts, err := ParseModelSystemPrompts("  "); err != nil || len(prompts) != 0 {
		t.Fatalf("空值 prompts = %#v, err = %v", prompts, err)
	}
	for _, value := range []string{
		`[]`,
		`{"gemini-4-pro": "text"}`,
		`{"gemini-4-pro": {"txt": "a"}}`,
		`{"gemini-4-pro": {"mode": "insert", "text": "a"}}`,
		`{" ": {"text": "a"}}`,
		`{"gemini-4-pro": {"text": "a"}, "models/gemini-4-pro": {"text": "b"}}`,
		`{"gemini-4-pro": {"text": "a"}} {}`,
		`{"gemini-4-pro": {"text": "a"}`,
		`{"gemini-4-pro": {"text": "` + strings.Repeat("a", maxModelSystemPrompts) + `"}}`,
		`{"gemini-4-pro": {"mode": "append", "text": "a", "rules": [{"pattern": "a", "replacement": "b"}]}}`,
		`{"gemini-4-pro": {"mode": "replace", "text": "a", "rules": [{"pattern": "a", "replacement": "b"}]}}`,
		`{"gemini-4-pro": {"mode": "replace", "rules": [{"pattern": "", "replacement": "b"}]}}`,
		`{"gemini-4-pro": {"mode": "replace", "rules": [{"pattern": "(unclosed", "replacement": "b"}]}}`,
		`{"gemini-4-pro": {"mode": "replace", "rules": [{"pattern": "(?<=a)b", "replacement": "c"}]}}`,
		`{"gemini-4-pro": {"mode": "replace", "rules": [{"pattern": "a", "replace": "b"}]}}`,
	} {
		if _, err := ParseModelSystemPrompts(value); err == nil {
			t.Errorf("ParseModelSystemPrompts(%.60q) 应报错", value)
		}
	}
	if _, err := ParseModelSystemPrompts(`{"gemini-4-pro": {"mode": "replace", "rules": [{"pattern": "(unclosed", "replacement": "b", "literal": true}]}}`); err != nil {
		t.Errorf("纯文本规则不按正则编译: %v", err)
	}
}

// TestParseModelSystemPromptsLegacyReplace 核对旧版替换方式写 text 或什么都不写时改写为一条整段替换规则，文字中的 $ 写成 $$ 以免被当作捕获组引用
func TestParseModelSystemPromptsLegacyReplace(t *testing.T) {
	prompts, err := ParseModelSystemPrompts(`{"a": {"mode": "replace", "text": "  价格 $5，见 ${1}  "}, "b": {"mode": "replace", "text": ""}, "c": {"mode": "replace"}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]ModelSystemPrompt{
		"a": {Mode: "replace", Rules: []ModelSystemPromptRule{{Pattern: WholeSystemPromptPattern, Replacement: "价格 $$5，见 $${1}"}}},
		"b": {Mode: "replace", Rules: []ModelSystemPromptRule{{Pattern: WholeSystemPromptPattern}}},
		"c": {Mode: "replace", Rules: []ModelSystemPromptRule{{Pattern: WholeSystemPromptPattern}}},
	}
	if !reflect.DeepEqual(prompts, want) {
		t.Fatalf("prompts = %#v", prompts)
	}
}

// TestModelSystemPromptsEnvRoundTrip 核对多行、带引号与中文的系统提示词写入 .env 后成为一行并原样读回，超过 bufio 默认 64 KB 的一行也能读取
func TestModelSystemPromptsEnvRoundTrip(t *testing.T) {
	encoded, err := json.Marshal(map[string]ModelSystemPrompt{
		"gemini-4-pro": {Mode: "append", Text: "规则一：回答用中文。\n规则二：代码写 \"Go\"，# 不是注释。\n" + strings.Repeat("长文本", 30000)},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := writeTestEnv(t, "")
	cfg := Default()
	cfg.ModelSystemPrompts = string(encoded)
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	content := readTestEnv(t, path)
	_, line, _ := strings.Cut(content, "MODEL_SYSTEM_PROMPTS=")
	line, _, _ = strings.Cut(line, "\n")
	if len(line) <= 64*1024 || strings.Count(content, "MODEL_SYSTEM_PROMPTS=") != 1 {
		t.Fatalf(".env 有 %d 字节，MODEL_SYSTEM_PROMPTS 一行 %d 字节", len(content), len(line))
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ModelSystemPrompts != string(encoded) || len(loaded.Invalid) != 0 {
		t.Fatalf("读回的值不同，invalid = %v", loaded.Invalid)
	}
}

// TestModelSystemPromptsInvalidUsesDefault 核对 .env 或环境变量中格式不符的 MODEL_SYSTEM_PROMPTS 按空配置加载并记入无效项，不阻止启动
func TestModelSystemPromptsInvalidUsesDefault(t *testing.T) {
	path := writeTestEnv(t, `MODEL_SYSTEM_PROMPTS='{"gemini-4-pro": {"mode": "insert"}}'`+"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ModelSystemPrompts != "" || len(cfg.Invalid) != 1 || cfg.Invalid[0].Key != "MODEL_SYSTEM_PROMPTS" {
		t.Fatalf("cfg.ModelSystemPrompts = %q, invalid = %v", cfg.ModelSystemPrompts, cfg.Invalid)
	}
	t.Setenv("MODEL_SYSTEM_PROMPTS", `{"gemini-4-pro": {"text": "来自环境变量"}}`)
	cfg, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if prompts, _ := ParseModelSystemPrompts(cfg.ModelSystemPrompts); prompts["gemini-4-pro"].Text != "来自环境变量" || len(cfg.Invalid) != 0 {
		t.Fatalf("cfg.ModelSystemPrompts = %q, invalid = %v", cfg.ModelSystemPrompts, cfg.Invalid)
	}
}

// TestParseClientPromptRules 核对客户端规则保持书写顺序、名称与识别文字去掉首尾空白、可以没有识别文字与规则；格式不符、名称为空或重复、pattern 为空与正则无效时报错
func TestParseClientPromptRules(t *testing.T) {
	clients, err := ParseClientPromptRules(`{" Zed ": {"match": " You are Zed ", "rules": [{"pattern": "(?i)zed (\\w+)", "replacement": " $1 "}]}, "Any": {"rules": [{"pattern": "a.b", "literal": true}]}, "Empty": {}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []ClientPromptRules{
		{Client: "Zed", Match: "You are Zed", Rules: []ModelSystemPromptRule{{Pattern: `(?i)zed (\w+)`, Replacement: " $1 "}}},
		{Client: "Any", Rules: []ModelSystemPromptRule{{Pattern: "a.b", Literal: true}}},
		{Client: "Empty"},
	}
	if !reflect.DeepEqual(clients, want) {
		t.Fatalf("clients = %#v", clients)
	}
	if clients, err := ParseClientPromptRules("  "); err != nil || len(clients) != 0 {
		t.Fatalf("空值 clients = %#v, err = %v", clients, err)
	}
	for _, value := range []string{
		`[]`,
		`{"Zed": "You are Zed"}`,
		`{"Zed": {"text": "a"}}`,
		`{" ": {"rules": []}}`,
		`{"Zed": {"rules": []}, " Zed ": {"rules": []}}`,
		`{"Zed": {"rules": []}} {}`,
		`{"Zed": {"rules": [{"pattern": "", "replacement": "b"}]}}`,
		`{"Zed": {"rules": [{"pattern": "(unclosed", "replacement": "b"}]}}`,
		`{"Zed": {"match": "` + strings.Repeat("a", maxModelSystemPrompts) + `"}}`,
	} {
		if _, err := ParseClientPromptRules(value); err == nil {
			t.Errorf("ParseClientPromptRules(%.60q) 应报错", value)
		}
	}
}
