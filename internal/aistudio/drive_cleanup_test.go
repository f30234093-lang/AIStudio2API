package aistudio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"
)

// cleanupDriveTransport 只接受 valid 令牌删除 Drive 文件，GenerateAccessToken 依次返回 issued 中的令牌
type cleanupDriveTransport struct {
	mu       sync.Mutex
	valid    string
	issued   []string
	generate int
	deletes  []string
}

func (t *cleanupDriveTransport) Do(_ context.Context, rpc RPCRequest) (*RPCResponse, error) {
	if rpc.Method != "GenerateAccessToken" {
		return nil, fmt.Errorf("意外的 RPC %s", rpc.Method)
	}
	t.mu.Lock()
	token := t.issued[min(t.generate, len(t.issued)-1)]
	t.generate++
	t.mu.Unlock()
	body, err := json.Marshal([]string{token})
	if err != nil {
		return nil, err
	}
	return &RPCResponse{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {JSONProtobufContentType}},
		Body:       io.NopCloser(bytes.NewReader(body)),
	}, nil
}

func (t *cleanupDriveTransport) UploadDrive(context.Context, string, string, UploadRequest) (FileRef, error) {
	return FileRef{}, errors.New("意外的 DriveUpload")
}

func (t *cleanupDriveTransport) DownloadDrive(context.Context, string, string, string) (MediaStream, error) {
	return MediaStream{}, errors.New("意外的 DriveDownload")
}

func (t *cleanupDriveTransport) DeleteDrive(_ context.Context, _ string, token string, _ string) error {
	t.mu.Lock()
	t.deletes = append(t.deletes, token)
	valid := t.valid
	t.mu.Unlock()
	if token != valid {
		return driveUploadRPCError("DriveDelete", http.StatusUnauthorized, []byte(`{"error":{"code":401,"message":"Invalid Credentials"}}`))
	}
	return nil
}

// TestTemporaryFileCopiesCleanupRefreshesRejectedToken 验证清理临时 Drive 副本时，DriveDelete 以 401 拒绝缓存中或副本记录的令牌后，失效该令牌、重新申请并用新令牌再删一次；申请到的仍是同一令牌时不重试并保留 401
func TestTemporaryFileCopiesCleanupRefreshesRejectedToken(t *testing.T) {
	const accountID = "u@example.com"
	cases := []struct {
		name string
		// cached 是清理前账户缓存中的令牌，为空时不写缓存
		cached string
		copies []temporaryDriveCopy
		issued []string
		// wantErr 表示清理应保留 DriveDelete 的 401
		wantErr      bool
		wantGenerate int
		wantDeletes  []string
		wantCached   string
	}{
		{
			name:   "缓存中的令牌被拒绝",
			cached: "stale",
			copies: []temporaryDriveCopy{{id: "a"}, {id: "b"}},
			issued: []string{"fresh"}, wantGenerate: 1,
			wantDeletes: []string{"fresh", "fresh", "stale", "stale"}, wantCached: "fresh",
		},
		{
			name:   "副本记录的令牌被拒绝",
			copies: []temporaryDriveCopy{{id: "a", token: "stale"}},
			issued: []string{"fresh"}, wantGenerate: 1,
			wantDeletes: []string{"fresh", "stale"}, wantCached: "fresh",
		},
		{
			name:   "重新申请到同一令牌",
			cached: "stale",
			copies: []temporaryDriveCopy{{id: "a"}},
			issued: []string{"stale"}, wantErr: true, wantGenerate: 1,
			wantDeletes: []string{"stale"}, wantCached: "stale",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			transport := &cleanupDriveTransport{valid: "fresh", issued: tc.issued}
			client := NewClient(ClientOptions{Transport: transport})
			pool := NewAccountPool([]*Account{{
				ID: accountID, Config: AccountConfig{Label: accountID, Enabled: true}, State: AccountReady,
			}}, 1)
			lease, err := pool.AcquireAccount(context.Background(), accountID)
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Release()
			account, authGen := lease.Account(), lease.AuthGeneration()
			if tc.cached != "" {
				client.storeDriveTokenFor(accountID, account, authGen, tc.cached, time.Now())
			}
			copies := &TemporaryFileCopies{client: client, lease: lease, copies: tc.copies}

			err = copies.Cleanup()
			if tc.wantErr != driveDeleteUnauthorized(err) || !tc.wantErr && err != nil {
				t.Fatalf("Cleanup() = %v，期望保留 401: %v", err, tc.wantErr)
			}
			transport.mu.Lock()
			generate, deletes := transport.generate, slices.Sorted(slices.Values(transport.deletes))
			transport.mu.Unlock()
			if generate != tc.wantGenerate {
				t.Fatalf("GenerateAccessToken 调用 %d 次，期望 %d 次", generate, tc.wantGenerate)
			}
			if !slices.Equal(deletes, tc.wantDeletes) {
				t.Fatalf("DriveDelete 所用令牌 = %v，期望 %v", deletes, tc.wantDeletes)
			}
			if cached := client.cachedDriveTokenFor(accountID, account, authGen); cached != tc.wantCached {
				t.Fatalf("清理后缓存令牌 = %q，期望 %q", cached, tc.wantCached)
			}
		})
	}
}
