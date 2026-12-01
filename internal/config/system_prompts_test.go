package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestParseModelSystemPrompts 核对键去掉 models/ 前缀、mode 省略时为 prepend 且不区分大小写、文字去掉首尾空白，格式不符、键为空或重复与未知 mode 时报错
func TestParseModelSystemPrompts(t *testing.T) {
	prompts, err := ParseModelSystemPrompts(`{"models/gemini-4-pro": {"text": "  你是代码审查员。\n只用中文。  "}, "gemini-4-*": {"mode": "Replace", "text": ""}}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompts) != 2 || prompts["gemini-4-pro"] != (ModelSystemPrompt{Mode: "prepend", Text: "你是代码审查员。\n只用中文。"}) || prompts["gemini-4-*"] != (ModelSystemPrompt{Mode: "replace"}) {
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
	} {
		if _, err := ParseModelSystemPrompts(value); err == nil {
			t.Errorf("ParseModelSystemPrompts(%.60q) 应报错", value)
		}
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
