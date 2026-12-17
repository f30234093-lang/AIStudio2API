package app

import (
	"strings"
	"unicode"

	"github.com/Mag1cFall/AIStudio2API/internal/aistudio"
	"github.com/Mag1cFall/AIStudio2API/internal/config"
)

func upstreamChannels(names []string) []aistudio.Channel {
	channels := make([]aistudio.Channel, 0, len(names))
	for _, name := range names {
		channels = append(channels, aistudio.Channel(name))
	}
	return channels
}

// modelChannels 解析 MODEL_CHANNELS；配置已在启动与保存时校验，此处忽略解析错误
func modelChannels(value string) map[string]aistudio.Channel {
	parsed, _ := config.ParseModelChannels(value)
	channels := make(map[string]aistudio.Channel, len(parsed))
	for model, channel := range parsed {
		channels[model] = aistudio.Channel(channel)
	}
	return channels
}

// modelAccounts 解析 MODEL_ACCOUNTS；配置已在启动与保存时校验，此处忽略解析错误
func modelAccounts(value string) map[string][]string {
	accounts, _ := config.ParseModelAccounts(value)
	return accounts
}

// modelSystemPrompts 把 MODEL_SYSTEM_PROMPTS 转成按模型查找的系统提示词，配置已在保存与启动时校验
func modelSystemPrompts(value string) aistudio.SystemPrompts {
	parsed, _ := config.ParseModelSystemPrompts(value)
	prompts := make(map[string]aistudio.SystemPrompt, len(parsed))
	for model, prompt := range parsed {
		prompts[model] = aistudio.SystemPrompt{Mode: aistudio.SystemPromptMode(prompt.Mode), Text: prompt.Text, Rules: systemPromptRules(prompt.Rules)}
	}
	return aistudio.NewSystemPrompts(prompts)
}

// clientPrompts 把 CLIENT_PROMPT_RULES 转成按顺序套用的客户端规则，配置已在保存与启动时校验
func clientPrompts(value string) []aistudio.ClientPrompt {
	parsed, _ := config.ParseClientPromptRules(value)
	clients := make([]aistudio.ClientPrompt, len(parsed))
	for index, client := range parsed {
		clients[index] = aistudio.NewClientPrompt(client.Match, systemPromptRules(client.Rules))
	}
	return clients
}

// systemPromptRules 预编译配置中的查找替换规则
func systemPromptRules(rules []config.ModelSystemPromptRule) []aistudio.SystemPromptRule {
	var compiled []aistudio.SystemPromptRule
	for _, rule := range rules {
		if item, err := aistudio.NewSystemPromptRule(rule.Pattern, rule.Replacement, rule.Literal); err == nil {
			compiled = append(compiled, item)
		}
	}
	return compiled
}

// accountOrder 把 ACCOUNT_ORDER 拆成依次排列的账户 ID
func accountOrder(value string) []string {
	return strings.FieldsFunc(value, func(char rune) bool { return char == ',' || unicode.IsSpace(char) })
}

// apiKeyAccounts 解析 API_KEY_ACCOUNTS；配置已在启动与保存时校验，此处忽略解析错误
func apiKeyAccounts(keys, bindings string) map[string][]string {
	accounts, _ := config.ParseAPIKeyAccounts(bindings, keys)
	return accounts
}
