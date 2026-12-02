# Grok ACP workspace/terminal integration — activation gate

Status: **not enabled**. The current production Grok transport remains text-only.
This change is a protocol/broker candidate, not a Runner or LOOP dispatch path.

## Reproducible findings (2026-12-02)

The personal Runner's installed `grok 2.0.6 (945b2101f8a1, public 1.0.97) [unified]`
supports OAuth text chat and ACP v1 initialize/new/prompt/load. Text-only
new/resume passed with the owner's profile, model `grok-4.7`, no API keys.

The released binary did **not** delegate filesystem or terminal operations when
the ACP initialize frame declared both filesystem capabilities and terminal.
With a private disposable cwd, an input visible only to a synthetic ACP
filesystem backend, and a synthetic terminal response (no host command
execution by the probe), it emitted zero filesystem/terminal RPCs.
A second probe with explicit tool allow rules still emitted zero delegated
RPCs. Finally, even with deny-all/disallowed native tools, the binary read a
private random synthetic file in the agent cwd and repeated its contents;
a subsequent permission request was cancelled and no output file was created.
This is affirmative evidence of a native filesystem path. The code must
not expose the owner's OAuth profile or a real project to this ACP execution.

The source implementation at xai-org/grok-build revision
2bdd1d6a6369de0e8c68132ea4539e9abd9e14a8 contains delegation code, but its
relationship to the installed released binary is unverified. ACP version
negotiation alone is insufficient.

## Candidate implementation and constraints

- Session-bound filesystem and terminal RPC, ordered negotiation, cancellation,
  bounded inbound/outbound frames, no arbitrary environment forwarding.
- Filesystem and terminal share a pinned workspace identity; no filesystem
  calls while a terminal exists. Linux mount IDs are checked at boundaries.
- Linux terminal executes in a bounded sanitized snapshot, with hidden files,
  symlinks, hardlinks and special files excluded. No real workspace mount, OAuth HOME, Docker socket or network. Hidden and known private-key names are excluded, but visible arbitrary secret filenames are not detected; hand over only a trusted, scoped source tree. Runtime uses fixed bwrap
  and systemd user scope, checking actual cgroup memory/pids/CPU/swap limits
  before executing. Terminal writes and build artifacts are disposable;
  persistent edits must go through the filesystem broker.
- The snapshot is bounded (128 MiB, 8192 entries); a larger or unsupported
  workspace is refused, not copied partially. No host shell fallback.
- The protocol currently rejects nonempty system instructions rather than
  silently weakening them. A verified launcher must supply policy at actual
  system-instruction priority.

## Risk register / gates before activation

| Severity | Risk | Required mitigation |
| --- | --- | --- |
| Critical | Installed CLI native file access despite ACP client capabilities and deny rules | Pin and verify a compatible released binary by exact build identity. Prove every allowed native tool is delegated or unavailable, including malicious path attempts. Never grant a real OAuth profile or workspace on an unverified build. |
| High | Workspace aliases/mutation outside platform fencing | Enforce exclusive Runner workspace lease for the entire turn (including shutdown), validate root and nested mounts, prohibit external mutators. |
| High | Launcher/session state and cancellation | Implement typed owner-only Runner launch, secure private native session mapping, actual system policy, cancellation and process-group cleanup. |
| High | Platform exposure | Add distinct coding capability only when the exact installed binary and sandbox are verified; gate Assistant/LOOP dispatch on personal Runner login, ownership, workspace lease and capability. No automatic fallback to generic CLI argv or host shell. |
| Medium | Compatibility | Linux-only terminal candidate requires verified bwrap, cgroup v2 and delegated systemd user scope. Snapshot terminal does not persist writes or mount hidden project assets. Document behavior in UI and test supported environments. |
| High | Verification | Live integrated real-agent file read/edit/terminal test, malicious-path and cancellation tests, full CI/review, then merge/branch cleanup. |

The current code intentionally has no real Grok launcher or advertised coding
capability. Do not enable it from CLI version detection or generic Runner dispatch.

## Candidate verification

On the personal Linux Runner, the opt-in sandbox test and the synthetic-agent end-to-end ACP RPC test passed with the real bwrap/cgroup backend under the Go race detector. The latter verified delegated file read/write, terminal execution on the edited snapshot, denied hidden assets, and ephemeral terminal writes. This is not real Grok CLI or LOOP end-to-end verification.

## Follow-up verification (2026-12-02)

- Fixed the Linux filesystem open race: O_PATH pins the inode before any read
  open, rejects special files, symlinks, hardlinks and other mounts, and reopens
  only the verified pinned descriptor. A regression replaces the directory
  entry with a FIFO after pinning and checks that the old inode is read;
  a hardlink created after pinning is refused. Exclusive mutation lease
  remains mandatory for versioned writes and non-Linux file operations.
- Terminal explicitly verifies the expected systemd scope's cgroup identity
  and its kernel populated flag on teardown. A scope that cannot be verified
  empty poisons the broker; no new files or terminals can be dispatched and
  the fatal error reaches the launcher before a successful turn event. A future owner-only launcher must
  quarantine the workspace lease on this exact error, not retry it.
- Actual Linux cancellation test starts a command, cancels it, verifies the
  isolated scope is gone or empty, and passes under the race detector.
- The installed unified CLI reports update 2.0.7 available. The public stable
  Grok Build binary 1.0.98 (11c359439e88), downloaded separately from the
  official installer artifact, SHA-256
  60e9ae9afbe0f06ed154877593a31a26460b6bc61374ebab1ec1009261c5b0aa,
  negotiates ACP v1 but returns Authentication required at session/new
  using the current unified profile. The installed binary was not replaced.
  The public CLI needs its own authorized login; no delegation outcome can
  be asserted for it. No verified standalone unified 2.0.7 artifact was found.
- Activation stays blocked until a real authenticated CLI delegates
  operations and passes adversarial tests. Do not migrate or extract OAuth
  credentials between CLI families.
