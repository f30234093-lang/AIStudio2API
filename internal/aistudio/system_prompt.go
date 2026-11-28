package aistudio

import (
	"slices"
	"strings"
)

// SystemPromptMode 是按模型配置的系统提示词与客户端系统提示的合并方式
type SystemPromptMode string

const (
	// SystemPromptPrepend 把配置的文字放在客户端系统提示之前
	SystemPromptPrepend SystemPromptMode = "prepend"
	// SystemPromptAppend 把配置的文字放在客户端系统提示之后
	SystemPromptAppend SystemPromptMode = "append"
	// SystemPromptReplace 丢掉客户端系统提示，只用配置的文字
	SystemPromptReplace SystemPromptMode = "replace"
)

// systemPromptSeparator 是配置的文字与客户端系统提示之间的空行，系统指令各段按 SystemText 直接连接
const systemPromptSeparator = "\n\n"

// SystemPrompt 是一个模型 ID 或通配项配置的系统提示词，零值不改动系统指令
type SystemPrompt struct {
	Mode SystemPromptMode
	Text string
}

// SystemPrompts 是按模型 ID 或通配项查找的系统提示词，零值表示没有配置
type SystemPrompts struct {
	// exact 是不含 * 的模型 ID 的配置
	exact map[string]SystemPrompt
	// patterns 是含 * 的通配项，按除 * 外的字符数从多到少、再按键的字典序排列
	patterns []systemPromptPattern
}

// systemPromptPattern 是一条通配项与除 * 外的字符数
type systemPromptPattern struct {
	pattern string
	literal int
	prompt  SystemPrompt
}

// NewSystemPrompts 按模型 ID 或含 * 的通配项建立查找表，键去掉首尾空白与 models/ 前缀，空键忽略
func NewSystemPrompts(prompts map[string]SystemPrompt) SystemPrompts {
	var table SystemPrompts
	for key, prompt := range prompts {
		key = strings.TrimPrefix(strings.TrimSpace(key), "models/")
		switch {
		case key == "":
		case strings.Contains(key, "*"):
			table.patterns = append(table.patterns, systemPromptPattern{pattern: key, literal: len(key) - strings.Count(key, "*"), prompt: prompt})
		default:
			if table.exact == nil {
				table.exact = make(map[string]SystemPrompt)
			}
			table.exact[key] = prompt
		}
	}
	slices.SortFunc(table.patterns, func(left, right systemPromptPattern) int {
		if left.literal != right.literal {
			return right.literal - left.literal
		}
		return strings.Compare(left.pattern, right.pattern)
	})
	return table
}

// Lookup 返回模型请求套用的系统提示词：先按精确 ID 依次查 systemPromptModels 给出的型号，都没有时取能匹配其中任一型号、除 * 外字符最多的通配项，一样多时取键按字典序在前的项
func (p SystemPrompts) Lookup(modelID string, search bool) (SystemPrompt, bool) {
	if len(p.exact) == 0 && len(p.patterns) == 0 {
		return SystemPrompt{}, false
	}
	models := systemPromptModels(modelID, search)
	for _, model := range models {
		if prompt, ok := p.exact[model]; ok {
			return prompt, true
		}
	}
	for _, pattern := range p.patterns {
		if slices.ContainsFunc(models, func(model string) bool { return wildcardMatch(pattern.pattern, model) }) {
			return pattern.prompt, true
		}
	}
	return SystemPrompt{}, false
}

// systemPromptModels 返回查找系统提示词时依次使用的型号：搜索型号先查 <模型>-search，再查模型本身；-build 型号最后查去掉 -build 的基础模型
func systemPromptModels(modelID string, search bool) []string {
	modelID = strings.TrimPrefix(strings.TrimSpace(modelID), "models/")
	models := []string{modelID}
	if search {
		models = []string{modelID + searchModelAliasSuffix, modelID}
	}
	if base, ok := strings.CutSuffix(modelID, assistantModelSuffix); ok && base != "" {
		models = append(models, base)
	}
	return models
}

// wildcardMatch 判断 value 是否匹配只含 * 通配的 pattern，* 匹配任意长度的字符
func wildcardMatch(pattern, value string) bool {
	pieces := strings.Split(pattern, "*")
	if len(pieces) == 1 {
		return pattern == value
	}
	first, last := pieces[0], pieces[len(pieces)-1]
	if len(value) < len(first)+len(last) || !strings.HasPrefix(value, first) || !strings.HasSuffix(value, last) {
		return false
	}
	value = value[len(first) : len(value)-len(last)]
	for _, piece := range pieces[1 : len(pieces)-1] {
		index := strings.Index(value, piece)
		if index < 0 {
			return false
		}
		value = value[index+len(piece):]
	}
	return true
}

// apply 按模式把配置的文字并入已按 clientSystem 改写的系统指令：前置与后置时作为单独一段，与客户端系统提示隔一个空行；替换时只留配置的文字，文字为空时没有系统指令
func (prompt SystemPrompt) apply(system []string) []string {
	if prompt.Mode == SystemPromptReplace {
		if prompt.Text == "" {
			return nil
		}
		return []string{prompt.Text}
	}
	switch {
	case prompt.Text == "":
		return system
	case len(system) == 0:
		return []string{prompt.Text}
	case prompt.Mode == SystemPromptAppend:
		return append(slices.Clip(system), systemPromptSeparator+prompt.Text)
	default:
		return append([]string{prompt.Text + systemPromptSeparator}, system...)
	}
}

// modelSystem 先按 clientSystem 改写客户端系统提示，再并入按模型配置的系统提示词，配置的文字不经 clientSystem 删句；Generate 与 CountTokens 都经此改写系统指令
func modelSystem(system []string, configured SystemPrompt) []string {
	return configured.apply(clientSystem(system))
}
