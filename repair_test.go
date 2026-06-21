package main

import (
	"strings"
	"testing"
)

func TestUpdatePolicyContent(t *testing.T) {
	input := strings.Join([]string{
		"<policyconfig>",
		"  <allow_active>auth_admin_keep</allow_active>",
		"  <allow_active> auth_admin_keep </allow_active>",
		"</policyconfig>",
	}, "\n")

	updated, count := updatePolicyContent(input)
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	if strings.Contains(updated, "auth_admin_keep") {
		t.Fatalf("updated policy still contains auth_admin_keep: %s", updated)
	}
	if !strings.Contains(updated, "<allow_active>yes</allow_active>") {
		t.Fatalf("updated policy missing compact yes: %s", updated)
	}
	if !strings.Contains(updated, "<allow_active> yes </allow_active>") {
		t.Fatalf("updated policy missing spaced yes: %s", updated)
	}
}

func TestUpdateFstabContentAddsAndIsIdempotent(t *testing.T) {
	input := "# /etc/fstab\nUUID=old / ext4 defaults 0 1\n"
	updated, changed := updateFstabContent(input, "abcd-1234", "/run/media/deck/Game", "ntfs")
	if !changed {
		t.Fatal("expected fstab to change")
	}
	want := "UUID=abcd-1234 /run/media/deck/Game ntfs defaults,nofail 0 0"
	if !strings.Contains(updated, want) {
		t.Fatalf("missing line %q in %q", want, updated)
	}

	again, changed := updateFstabContent(updated, "abcd-1234", "/run/media/deck/Game", "ntfs")
	if changed {
		t.Fatalf("idempotent update reported changed: %q", again)
	}
	if again != updated {
		t.Fatalf("idempotent update mutated content\nbefore=%q\nafter=%q", updated, again)
	}
}

func TestUpdateFstabContentReplacesExistingMount(t *testing.T) {
	input := "UUID=old /run/media/deck/Game ntfs defaults 0 0\n"
	updated, changed := updateFstabContent(input, "new", "/run/media/deck/Game", "ntfs")
	if !changed {
		t.Fatal("expected replacement")
	}
	if strings.Contains(updated, "UUID=old") {
		t.Fatalf("old UUID still present: %q", updated)
	}
	if !strings.Contains(updated, "UUID=new /run/media/deck/Game ntfs defaults,nofail 0 0") {
		t.Fatalf("new mount missing: %q", updated)
	}
}
