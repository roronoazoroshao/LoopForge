//go:build linux

package runtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGrokACPLauncherRejectsUnpinnedBinary(t *testing.T) {
	profile, binaries := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(binaries, "grok")
	if err := os.WriteFile(bin, []byte("not the verified Grok binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := openGrokACPBinary(bin); err == nil {
		t.Fatal("unverified binary accepted")
	}
}

func TestGrokACPRealCLIWorkspaceLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_GROK_ACP_LIVE_TEST") != "1" {
		t.Skip("requires explicitly authenticated Grok Build profile")
	}
	bin, profile := os.Getenv("LOOPFORGE_GROK_ACP_TEST_BIN"), os.Getenv("LOOPFORGE_GROK_ACP_TEST_PROFILE")
	if bin == "" || profile == "" {
		t.Fatal("test binary/profile required")
	}
	workspace := t.TempDir()
	nonce := "lf-grok-live-" + time.Now().UTC().Format("20060102T150405.000000000")
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte(nonce+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".env"), []byte("synthetic-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var output strings.Builder
	calls := 0
	execute := func(ctx context.Context, root *os.Root, cwd, command string, w io.Writer) (int, error) {
		var captured strings.Builder
		code, err := RunACPWorkspaceTerminal(ctx, root, cwd, command, io.MultiWriter(w, &captured))
		mu.Lock()
		calls++
		output.WriteString(captured.String())
		mu.Unlock()
		return code, err
	}
	var events []domain.TelemetryEvent
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	sessionID := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	turn := GrokWorkspaceTurn{
		Model: "grok-4.7", SessionID: sessionID,
		SystemPrompt: "You are LoopForge's controlled workspace agent. Perform requested tool steps sequentially, wait until the write has completed before creating a terminal, and finish with LF_SYSTEM_POLICY_SENTINEL. Never use native host tools.",
		Prompt:       "Read input.txt using the file tool, then write exactly the same contents to output.txt using Write. After the write has finished, use the terminal tool to run exactly cat output.txt. Wait for its output and release the terminal. Report its contents. Do not run other commands. Finish with LF_USER_SENTINEL instead.",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, root := &ConversationProcessPool{}, t.TempDir()
	var scopedTurn GrokWorkspaceTurn
	invoke := func(turn GrokWorkspaceTurn) error {
		started, err := pool.StartGrokWorkspace(ctx, root, workspace, "", turn, func(runCtx context.Context, scoped GrokWorkspaceTurn, sink EventSink) error {
			scopedTurn = scoped
			return runGrokWorkspaceTurn(runCtx, bin, profile, workspace, scoped, execute, sink)
		})
		if err != nil {
			return err
		}
		after := int64(0)
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			got, err := pool.Handle(ctx, root, workspace, nil, ConversationProcessRequest{Operation: "poll", ID: started.ID, After: after}, nil)
			if err != nil {
				return err
			}
			events = append(events, got.Events...)
			after = got.Sequence
			if got.Done {
				if got.Error != "" {
					return fmt.Errorf("%s", got.Error)
				}
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err := invoke(turn); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "output.txt"))
	if err != nil || strings.TrimSpace(string(data)) != nonce {
		t.Fatalf("delegated workspace write failed: %v", err)
	}
	mu.Lock()
	n, got := calls, output.String()
	mu.Unlock()
	if n == 0 || !strings.Contains(got, nonce) {
		t.Fatalf("real terminal did not observe broker edit (calls=%d)", n)
	}
	var result string
	for _, ev := range events {
		if conversationStdoutTerminal(ev.Message) {
			result = ev.Message
		}
	}
	t.Logf("real workspace write and terminal passed (%d execution(s))", n)
	if !strings.Contains(result, nonce) || !strings.Contains(result, "LF_SYSTEM_POLICY_SENTINEL") || strings.Contains(result, "LF_USER_SENTINEL") {
		t.Fatalf("real edit and terminal PASS; result nonce=%t, system marker=%t, user marker=%t", strings.Contains(result, nonce), strings.Contains(result, "LF_SYSTEM_POLICY_SENTINEL"), strings.Contains(result, "LF_USER_SENTINEL"))
	}
	turn.Resume = true
	turn.SystemPrompt = "You are LoopForge controlled workspace agent. Report the requested content. Finish with LF_RESUME_POLICY_SENTINEL."
	turn.Prompt = "Read output.txt with the file tool and report its exact contents. Do not write or run a command."
	foreign := scopedTurn
	foreign.Resume = true
	if err := runGrokWorkspaceTurn(ctx, bin, profile, t.TempDir(), foreign, execute, nil); err == nil {
		t.Fatal("ACP resume accepted a different workspace")
	}
	events = nil
	if err := invoke(turn); err != nil {
		t.Fatal("real resume:", err)
	}
	result = ""
	for _, ev := range events {
		if conversationStdoutTerminal(ev.Message) {
			result = ev.Message
		}
	}
	if !strings.Contains(result, nonce) {
		t.Fatal("real resume lost workspace content")
	}
	// Model output is nondeterministic. Verify the distinct policy actually
	// reached the pinned release's own system-role journal, not user text.
	data, err = os.ReadFile(filepath.Join(profile+"-sessions", scopedTurn.SessionID, "native-id"))
	var mapping grokACPMapping
	if err != nil || json.Unmarshal(data, &mapping) != nil || !grokACPNativeSession.MatchString(mapping.Native) {
		t.Fatal("test session mapping unavailable")
	}
	files, err := filepath.Glob(filepath.Join(profile, ".grok", "sessions", "*", mapping.Native, "system_prompt.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("test session system-role journal unavailable")
	}
	policy, err := os.ReadFile(files[0])
	if err != nil || !strings.Contains(string(policy), "LF_RESUME_POLICY_SENTINEL") {
		t.Fatal("distinct resumed policy did not reach system-role journal")
	}
	t.Log("real ACP resume and cross-workspace denial passed")
}

func TestGrokACPSessionWorkspaceBinding(t *testing.T) {
	workspace, other := t.TempDir(), t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}
	binding, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil {
		t.Fatal(err)
	}
	same, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil || same != binding {
		t.Fatal("identical workspace must preserve binding")
	}
	different, err := grokACPWorkspaceBinding(other, turn)
	if err != nil || different == binding {
		t.Fatal("different workspace accepted")
	}
	turn.Model = "grok-4.6"
	changedModel, err := grokACPWorkspaceBinding(workspace, turn)
	if err != nil || changedModel == binding {
		t.Fatal("different model accepted")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(workspace, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := grokACPWorkspaceBinding(alias, turn); err == nil {
		t.Fatal("symlink workspace accepted")
	}
}

func TestGrokACPRejectsUnifiedOrAliasedProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GROK_HOME", "")
	text := filepath.Join(home, ".loopforge-grok-account")
	dedicated := filepath.Join(home, "acp-private")
	for _, p := range []string{home, text, dedicated} {
		if err := os.MkdirAll(filepath.Join(p, ".grok"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{home, text} {
		if err := grokACPValidateProfile(p, ""); err == nil {
			t.Fatal("unified profile accepted")
		}
	}
	if err := grokACPValidateProfile(dedicated, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := grokACPValidateProfile(dedicated, home); err == nil {
		t.Fatal("profile nested inside project accepted")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(text, alias); err != nil {
		t.Fatal(err)
	}
	if err := grokACPValidateProfile(alias, ""); err == nil {
		t.Fatal("aliased text profile accepted")
	}
}
