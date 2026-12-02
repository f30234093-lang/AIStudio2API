package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mag1cFall/AIStudio2API/internal/aistudio"
	"github.com/Mag1cFall/AIStudio2API/internal/config"
)

type stubStateService struct {
	managedService
	state string
}

func (s *stubStateService) State() string { return s.state }

// TestAdminConfig 验证凭据保存、密码保留、热加载键不触发重启与仅必要键触发重启标记
func TestAdminConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	cfg := config.Default()
	cfg.AdminAuthEnabled = true
	cfg.AdminUsername = "operator"
	cfg.AdminPassword = "test-password"
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := aistudio.NewAccountPool(nil, 1)
	requests := newRequestRegistry()
	admin := &runtimeAdmin{configPath: path, requests: requests, pool: pool, service: &trackedService{pool: pool}}
	value, err := admin.RuntimeConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "test-password") || !value.AdminPasswordSet || !value.BuildNativeNonstream {
		t.Fatalf("config=%s", raw)
	}
	if value.AccountSwitchInterval != config.AccountSwitchIntervalOff || value.MaxQuotaSwitches != config.MaxQuotaSwitchesOff {
		t.Fatalf("default switch policy = interval:%q quota:%q", value.AccountSwitchInterval, value.MaxQuotaSwitches)
	}
	value.Proxy = "http://127.0.0.1:1234"
	value.AutoStart = true
	value.AccountSwitchInterval = "5"
	value.MaxQuotaSwitches = "1"
	if _, err := admin.UpdateRuntimeConfig(ctx, value); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load(path)
	if err != nil || saved.AdminPassword != cfg.AdminPassword {
		t.Fatalf("password changed: %v", err)
	}
	if !saved.AutoStart || saved.AccountSwitchInterval != "5" || saved.MaxQuotaSwitches != "1" {
		t.Fatalf("saved fields mismatch: auto_start=%v interval=%q quota=%q", saved.AutoStart, saved.AccountSwitchInterval, saved.MaxQuotaSwitches)
	}
	stateSvc := &stubStateService{state: "RUNNING"}
	requests.start(aistudio.GenerateRequest{ID: "req-active", Model: "gemini-flash-latest"}, func() {})
	manager := &runtimeManager{
		activeManagement: cfg,
		requests:         requests,
		current:          &runtimeGeneration{service: stateSvc, config: cfg},
	}
	password := "new-test-password"
	value.AdminPassword = &password
	value.APIKey = "new-hot-api-key"
	value.BuildNativeNonstream = false
	value.YouTubeLinks = false
	value.StripThoughtSignatures = true
	value.ContinuationRewrite = false
	value.ContinuationPrompt = "custom prompt"
	value.RequestTimeout = "90s"
	value.InitTimeout = "45s"
	value.FirstEventTimeout = "30"
	value.FirstEventHedge = "10"
	value.FirstEventHedgeModels = "gemini-2.5-pro"
	value.UpstreamChannels = []string{"playground", "build"}
	value.DiscoverHiddenModels = true
	value, err = admin.UpdateRuntimeConfig(ctx, value)
	if err != nil {
		t.Fatal(err)
	}
	decorated := manager.decorateRuntimeConfig(value, cfg)
	if decorated.ManagementRestartRequired || decorated.ServiceRestartRequired || decorated.AdminPassword != nil || decorated.ActiveRequests != 1 {
		t.Fatalf("hot reload fields should not require restart and should report active_requests=1: %+v", decorated)
	}
	// 仅修改监听地址或预览监听地址才触发管理进程重启
	value.ListenAddr = "127.0.0.1:2999"
	decorated = manager.decorateRuntimeConfig(value, cfg)
	if !decorated.ManagementRestartRequired {
		t.Fatalf("listen_addr change should require management restart: %+v", decorated)
	}
	value.ListenAddr = cfg.ListenAddr
	value.PreviewListenAddr = "127.0.0.1:3050"
	decorated = manager.decorateRuntimeConfig(value, cfg)
	if !decorated.ManagementRestartRequired {
		t.Fatalf("preview_listen_addr change should require management restart: %+v", decorated)
	}
	value.PreviewListenAddr = cfg.PreviewListenAddr
	// 修改 WAA_BACKEND / AISTUDIO_AUTH_STATES 仅在生成服务运行时触发重启标记，已停止时不触发
	value.WAABackend = config.WAABackendCamoufox
	stateSvc.state = "STOPPED"
	if got := manager.decorateRuntimeConfig(value, cfg); got.ServiceRestartRequired {
		t.Fatalf("stopped service should not require restart: %+v", got)
	}
	stateSvc.state = "RUNNING"
	if got := manager.decorateRuntimeConfig(value, cfg); !got.ServiceRestartRequired {
		t.Fatalf("running service should require restart on WAA_BACKEND change: %+v", got)
	}
	value.WAABackend = cfg.WAABackend
	value.AuthStates = "auth-other"
	if got := manager.decorateRuntimeConfig(value, cfg); !got.ServiceRestartRequired {
		t.Fatalf("running service should require restart on AISTUDIO_AUTH_STATES change: %+v", got)
	}
	value.AuthStates = cfg.AuthStates
	// 非法换号间隔与额度换号上限返回 400
	badInterval := value
	badInterval.AccountSwitchInterval = "0"
	if _, err := admin.UpdateRuntimeConfig(ctx, badInterval); err == nil {
		t.Fatal("ACCOUNT_SWITCH_INTERVAL=0 should be rejected")
	}
	badQuota := value
	badQuota.MaxQuotaSwitches = "-1"
	if _, err := admin.UpdateRuntimeConfig(ctx, badQuota); err == nil {
		t.Fatal("MAX_QUOTA_SWITCHES=-1 should be rejected")
	}
	value.AdminPassword = new(string)
	_, err = admin.UpdateRuntimeConfig(ctx, value)
	var status interface{ HTTPStatus() int }
	if !errors.As(err, &status) || status.HTTPStatus() != http.StatusBadRequest {
		t.Fatalf("empty enabled password error = %v", err)
	}
	value.AdminAuthEnabled = false
	if _, err := admin.UpdateRuntimeConfig(ctx, value); err != nil {
		t.Fatal(err)
	}
}

// TestAdminConfigModelSystemPrompts 核对管理接口保存的按模型系统提示词写入 .env 并随配置返回，转换后的查找表让 -build 型号沿用基础模型的配置，格式不符时拒绝保存
func TestAdminConfigModelSystemPrompts(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := config.Default().Save(path); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool := aistudio.NewAccountPool(nil, 1)
	admin := &runtimeAdmin{configPath: path, requests: newRequestRegistry(), pool: pool, service: &trackedService{pool: pool}}
	value, err := admin.RuntimeConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	prompts := `{"gemini-4-flash":{"mode":"replace","rules":[{"pattern":"(?i)claude (\\w+)","replacement":"Gemini $1"},{"pattern":"(tabs)","replacement":"spaces","literal":true}]},"gemini-4-pro":{"mode":"append","text":"第一行\n第二行"}}`
	value.ModelSystemPrompts = prompts
	if value, err = admin.UpdateRuntimeConfig(ctx, value); err != nil || value.ModelSystemPrompts != prompts {
		t.Fatalf("value.ModelSystemPrompts = %q, err = %v", value.ModelSystemPrompts, err)
	}
	saved, err := config.Load(path)
	if err != nil || saved.ModelSystemPrompts != prompts {
		t.Fatalf("saved.ModelSystemPrompts = %q, err = %v", saved.ModelSystemPrompts, err)
	}
	table := modelSystemPrompts(saved.ModelSystemPrompts)
	prompt, ok := table.Lookup("gemini-4-pro-build", false)
	if !ok || prompt.Mode != aistudio.SystemPromptAppend || prompt.Text != "第一行\n第二行" || len(prompt.Rules) != 0 {
		t.Fatalf("prompt = %+v, ok = %v", prompt, ok)
	}
	if prompt, ok = table.Lookup("gemini-4-flash", false); !ok || prompt.Mode != aistudio.SystemPromptReplace || len(prompt.Rules) != 2 {
		t.Fatalf("replace prompt = %+v, ok = %v", prompt, ok)
	}
	for _, invalid := range []string{
		`{"gemini-4-pro":{"mode":"insert"}}`,
		`{"gemini-4-pro":{"mode":"replace","rules":[{"pattern":"(unclosed","replacement":""}]}}`,
	} {
		value.ModelSystemPrompts = invalid
		if _, err := admin.UpdateRuntimeConfig(ctx, value); err == nil {
			t.Fatalf("%s 应拒绝保存", invalid)
		}
	}
}

// TestAdminConfigClientPromptRules 核对管理接口保存的客户端规则写入 .env 并随配置返回，格式不符时拒绝保存
func TestAdminConfigClientPromptRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := config.Default().Save(path); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool := aistudio.NewAccountPool(nil, 1)
	admin := &runtimeAdmin{configPath: path, requests: newRequestRegistry(), pool: pool, service: &trackedService{pool: pool}}
	value, err := admin.RuntimeConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rules := `{"Zed":{"match":"You are Zed","rules":[{"pattern":"(?s)<identity>.*?</identity>\\n?","replacement":""}]},"Any":{"rules":[]}}`
	value.ClientPromptRules = rules
	if value, err = admin.UpdateRuntimeConfig(ctx, value); err != nil || value.ClientPromptRules != rules {
		t.Fatalf("value.ClientPromptRules = %q, err = %v", value.ClientPromptRules, err)
	}
	saved, err := config.Load(path)
	if err != nil || saved.ClientPromptRules != rules {
		t.Fatalf("saved.ClientPromptRules = %q, err = %v", saved.ClientPromptRules, err)
	}
	if clients := clientPrompts(saved.ClientPromptRules); len(clients) != 2 {
		t.Fatalf("clients = %+v", clients)
	}
	value.ClientPromptRules = `{"Zed":{"rules":[{"pattern":"(unclosed","replacement":""}]}}`
	if _, err := admin.UpdateRuntimeConfig(ctx, value); err == nil {
		t.Fatal("正则无效时应拒绝保存")
	}
}
