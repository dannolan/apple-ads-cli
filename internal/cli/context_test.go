package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Execute(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func TestContextCreateActivatesAndCurrent(t *testing.T) {
	configDir := t.TempDir()
	stdout, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["context"] != "work" || payload["active"] != true {
		t.Fatalf("expected work context to be active after create: %#v", payload)
	}

	stdout, stderr, code = run(t, "context", "current", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("context current failed: %s", stderr)
	}
	if !strings.Contains(stdout, `"context": "work"`) {
		t.Fatalf("expected active context work, got: %s", stdout)
	}
}

func TestContextListShowsDefaultAndNamed(t *testing.T) {
	configDir := t.TempDir()
	if _, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	stdout, stderr, code := run(t, "context", "list", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("context list failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["active"] != "work" {
		t.Fatalf("expected active work, got %#v", payload)
	}
	rows := payload["contexts"].([]any)
	if len(rows) != 2 {
		t.Fatalf("expected two contexts, got %#v", rows)
	}
	names := map[string]bool{}
	active := map[string]bool{}
	for _, raw := range rows {
		row := raw.(map[string]any)
		names[row["name"].(string)] = true
		active[row["name"].(string)] = row["active"].(bool)
	}
	if !names["default"] || !names["work"] {
		t.Fatalf("expected default and work contexts, got %#v", names)
	}
	if !active["work"] || active["default"] {
		t.Fatalf("expected only work to be marked active: %#v", active)
	}
}

func TestContextAppIsolationAcrossSwitch(t *testing.T) {
	configDir := t.TempDir()

	if _, stderr, code := run(t, "config", "app", "add", "--app-id", "111", "--name", "Default App", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("default app add failed: %s", stderr)
	}
	if _, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	if _, stderr, code := run(t, "config", "app", "add", "--app-id", "999", "--name", "Work App", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("work app add failed: %s", stderr)
	}

	adamID := func(t *testing.T) float64 {
		t.Helper()
		stdout, stderr, code := run(t, "campaigns", "create", "--name", "Brand", "--config-dir", configDir, "--json")
		if code != 0 {
			t.Fatalf("campaigns create dry-run failed: %s", stderr)
		}
		var payload map[string]any
		if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
			t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
		}
		return payload["body"].(map[string]any)["adamId"].(float64)
	}

	if got := adamID(t); got != 999 {
		t.Fatalf("expected work app adamId 999, got %v", got)
	}
	if _, stderr, code := run(t, "context", "use", "default", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context use default failed: %s", stderr)
	}
	if got := adamID(t); got != 111 {
		t.Fatalf("expected default app adamId 111, got %v", got)
	}
}

func TestContextFlagOverridesActive(t *testing.T) {
	configDir := t.TempDir()
	if _, stderr, code := run(t, "config", "app", "add", "--app-id", "111", "--name", "Default App", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("default app add failed: %s", stderr)
	}
	if _, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	if _, stderr, code := run(t, "config", "app", "add", "--app-id", "999", "--name", "Work App", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("work app add failed: %s", stderr)
	}
	stdout, stderr, code := run(t, "campaigns", "create", "--name", "Brand", "--config-dir", configDir, "--context", "default", "--json")
	if code != 0 {
		t.Fatalf("campaigns create dry-run failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["body"].(map[string]any)["adamId"].(float64) != 111 {
		t.Fatalf("expected --context default to use adamId 111, got %#v", payload)
	}
}

func TestConfigInitWritesToExplicitContext(t *testing.T) {
	configDir := t.TempDir()
	stdout, stderr, code := run(t, "config", "init",
		"--org-id", "1", "--client-id", "client", "--team-id", "team", "--key-id", "key",
		"--private-key", "/tmp/key.pem",
		"--config-dir", configDir, "--context", "work", "--json")
	if code != 0 {
		t.Fatalf("config init failed: %s", stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &payload); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if payload["context"] != "work" {
		t.Fatalf("expected context work in init output, got %#v", payload)
	}

	stdout, stderr, code = run(t, "config", "show", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("config show failed: %s", stderr)
	}
	var show map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &show); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if show["active_context"] != "default" {
		t.Fatalf("expected active_context default, got %#v", show)
	}
	if show["context"] != "default" {
		t.Fatalf("expected resolved context default, got %#v", show)
	}
	creds := show["credentials"].(map[string]any)
	if creds["org_id"].(float64) != 0 {
		t.Fatalf("expected default context to stay unconfigured, got %#v", show)
	}

	stdout, stderr, code = run(t, "config", "show", "--config-dir", configDir, "--context", "work", "--json")
	if code != 0 {
		t.Fatalf("config show failed: %s", stderr)
	}
	if err := json.Unmarshal(bytes.TrimSpace([]byte(stdout)), &show); err != nil {
		t.Fatalf("stdout was not JSON: %v\n%s", err, stdout)
	}
	if show["context"] != "work" {
		t.Fatalf("expected resolved context work, got %#v", show)
	}
	creds = show["credentials"].(map[string]any)
	if creds["org_id"].(float64) != 1 {
		t.Fatalf("expected work context credentials, got %#v", show)
	}
}

func TestContextRemoveResetsActiveToDefault(t *testing.T) {
	configDir := t.TempDir()
	if _, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	if _, stderr, code := run(t, "context", "remove", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context remove failed: %s", stderr)
	}
	stdout, stderr, code := run(t, "context", "current", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("context current failed: %s", stderr)
	}
	if !strings.Contains(stdout, `"context": "default"`) {
		t.Fatalf("expected active context to reset to default, got: %s", stdout)
	}
	stdout, stderr, code = run(t, "context", "list", "--config-dir", configDir, "--json")
	if code != 0 {
		t.Fatalf("context list failed: %s", stderr)
	}
	if strings.Contains(stdout, `"name": "work"`) {
		t.Fatalf("expected work context to be removed: %s", stdout)
	}
}

func TestContextRemoveErrors(t *testing.T) {
	configDir := t.TempDir()
	stdout, stderr, code := run(t, "context", "remove", "default", "--config-dir", configDir, "--json")
	if code == 0 {
		t.Fatalf("expected removing default context to fail, stdout: %s", stdout)
	}
	_, stderr, code = run(t, "context", "remove", "nope", "--config-dir", configDir, "--json")
	if code == 0 {
		t.Fatalf("expected removing unknown context to fail, stderr: %s", stderr)
	}
	_, stderr, code = run(t, "context", "use", "nope", "--config-dir", configDir, "--json")
	if code == 0 {
		t.Fatalf("expected using unknown context to fail, stderr: %s", stderr)
	}
	_, stderr, code = run(t, "context", "create", "bad/name", "--config-dir", configDir, "--json")
	if code == 0 {
		t.Fatalf("expected invalid context name to fail, stderr: %s", stderr)
	}
}

func TestContextListTable(t *testing.T) {
	configDir := t.TempDir()
	if _, stderr, code := run(t, "context", "create", "work", "--config-dir", configDir, "--json"); code != 0 {
		t.Fatalf("context create failed: %s", stderr)
	}
	stdout, stderr, code := run(t, "context", "list", "--config-dir", configDir, "--table")
	if code != 0 {
		t.Fatalf("context list --table failed: %s", stderr)
	}
	for _, want := range []string{"name", "active", "default", "work"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in table output: %s", want, stdout)
		}
	}
}
