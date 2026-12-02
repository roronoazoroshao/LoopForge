package runner

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGrokWorkspaceLeaseFencesAndQuarantines(t *testing.T) {
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}}
	req := domain.RunnerWorkspaceRequest{RunID: "test-loop", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared}
	run := func(ctx context.Context) error {
		if d.requestGate(req).TryRLock() {
			d.requestGate(req).RUnlock()
			t.Fatal("runner work was not fenced")
		}
		if !d.grokWorkspaceQuarantined(req.RunID) {
			t.Fatal("durable active marker missing")
		}
		if release, ok := d.admitGrokWorkspaceAccess(req.RunID); ok {
			release()
			t.Fatal("workspace RPC bypassed outer admission fence")
		}
		return nil
	}
	if err := d.runGrokWorkspaceWithLease(t.Context(), req, run); err != nil {
		t.Fatal(err)
	}
	if d.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("clean turn left a marker")
	}
	if err := d.runGrokWorkspaceWithLease(t.Context(), req, func(context.Context) error { return runtime.ErrACPTerminalCleanup }); !errors.Is(err, runtime.ErrACPTerminalCleanup) {
		t.Fatal(err)
	}
	if !d.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("uncertain teardown did not quarantine lease")
	}
	restarted := &Daemon{cfg: d.cfg}
	if !restarted.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("quarantine lost across restart")
	}
	if err := restarted.runGrokWorkspaceWithLease(t.Context(), req, func(context.Context) error { t.Fatal("quarantined workspace reused"); return nil }); err == nil {
		t.Fatal("quarantined workspace accepted")
	}
}

func TestRunnerGrokWorkspaceACPRealCLI(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	if os.Getenv("LOOPFORGE_GROK_ACP_LIVE_TEST") != "1" {
		t.Skip("requires dedicated authenticated public Grok profile")
	}
	bin, profile := os.Getenv("LOOPFORGE_GROK_ACP_TEST_BIN"), os.Getenv("LOOPFORGE_GROK_ACP_TEST_PROFILE")
	if bin == "" || profile == "" {
		t.Fatal("test binary/profile required")
	}
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root, DisableRunSandboxReuse: true, GrokACPBinary: bin, GrokACPProfile: profile}}
	workspace := filepath.Join(root, "runs", "test-loop", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("loop-acp-%d", time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte(nonce), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := runtime.NewConversationProcessID()
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("e", 64)
	req := domain.RunnerWorkspaceRequest{RunID: "test-loop", RunStatus: "succeeded", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Sandbox: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: domain.SandboxDriverNative}}}
	start := runtime.ConversationProcessRequest{Operation: "start", ID: id, SessionKey: key, GrokWorkspace: &runtime.GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "01234567-89ab-4cde-8fab-0123456789ab", SystemPrompt: "You are a LoopForge test workspace agent. Use only delegated tools.", Prompt: "Read input.txt and write exactly its content to output.txt. Wait for the write to finish, then execute cat output.txt via the terminal tool and report its output."}}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	req.Conversation = conversationRequest(t, start)
	got := d.conversationProcess(ctx, req)
	if got.Status != 200 {
		t.Fatalf("start: %+v", got)
	}
	var output strings.Builder
	after := int64(0)
	for ctx.Err() == nil {
		req.Conversation = conversationRequest(t, runtime.ConversationProcessRequest{Operation: "poll", SessionKey: key, ID: id, After: after})
		got = d.conversationProcess(ctx, req)
		if got.Status != 200 {
			t.Fatalf("poll: %+v", got)
		}
		var result runtime.ConversationProcessResult
		if err := json.Unmarshal(got.Payload, &result); err != nil {
			t.Fatal(err)
		}
		after = result.Sequence
		for _, ev := range result.Events {
			output.WriteString(ev.Message)
		}
		if result.Done {
			if result.Error != "" {
				t.Fatal(result.Error)
			}
			data, err := os.ReadFile(filepath.Join(workspace, "output.txt"))
			if err != nil || strings.TrimSpace(string(data)) != nonce || !strings.Contains(output.String(), nonce) {
				t.Fatal("Runner did not relay delegated workspace result")
			}
			if d.grokWorkspaceQuarantined(req.RunID) {
				t.Fatal("verified Runner turn retained lease")
			}
			t.Log("real Runner typed request, workspace edit, poll and lease cleanup passed")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal(ctx.Err())
}

func TestGrokWorkspaceManualTaskUsesActualOwnerGate(t *testing.T) {
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	workspace := filepath.Join(root, "runs", "owner-loop", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(workspace, alias); err != nil {
		t.Skip(err)
	}
	for _, path := range []string{workspace, alias, "runs/owner-loop/workspace"} {
		if got := d.taskGateKey(domain.RunnerTask{Workspace: path}); got != "owner-loop" {
			t.Fatalf("manual task gate=%q", got)
		}
	}
}
