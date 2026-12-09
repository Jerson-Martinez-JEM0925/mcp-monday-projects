package application_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jersonmartinez/mcp-monday-projects/internal/application"
)

func uploads(mutations []string) int {
	count := 0
	for _, m := range mutations {
		if strings.HasPrefix(m, "add_file_to_update:") {
			count++
		}
	}
	return count
}

func TestAddFileToUpdateFailsClosedWithoutItemWhenScoped(t *testing.T) {
	svc, port := newScoped(nil)
	if _, err := svc.AddFileToUpdate(ctx, "77", "", "a.txt", []byte("d")); err == nil || !strings.Contains(err.Error(), "item_id is required") {
		t.Fatalf("err = %v, want item_id required", err)
	}
	if uploads(port.Mutations) != 0 {
		t.Fatalf("upload reached the port: %v", port.Mutations)
	}
}

func TestAddFileToUpdateFailsClosedWithoutItemWhenAllowlisted(t *testing.T) {
	svc, port := newScoped(application.NewWriteGuard(false, []string{"100"}, nil))
	if _, err := svc.AddFileToUpdate(ctx, "77", "", "a.txt", []byte("d")); err == nil {
		t.Fatal("upload without item_id accepted under a board allowlist")
	}
	if uploads(port.Mutations) != 0 {
		t.Fatalf("upload reached the port: %v", port.Mutations)
	}
}

func TestAddFileToUpdateRejectsForeignItemAndUnownedUpdate(t *testing.T) {
	svc, port := newScoped(nil)
	_, err := svc.AddFileToUpdate(ctx, "77", "600", "a.txt", []byte("d"))
	wantScope(t, "foreign item", err)
	if _, err := svc.AddFileToUpdate(ctx, "99", "500", "a.txt", []byte("d")); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("unowned update err = %v", err)
	}
	if uploads(port.Mutations) != 0 {
		t.Fatalf("upload reached the port: %v", port.Mutations)
	}
}

func TestAddFileToUpdateRejectsBoardOutsideAllowlist(t *testing.T) {
	svc, port := newScoped(application.NewWriteGuard(false, []string{"999"}, nil))
	_, err := svc.AddFileToUpdate(ctx, "77", "500", "a.txt", []byte("d"))
	var guardErr *application.GuardError
	if !errors.As(err, &guardErr) {
		t.Fatalf("err = %v, want *GuardError", err)
	}
	if uploads(port.Mutations) != 0 {
		t.Fatalf("upload reached the port: %v", port.Mutations)
	}
}

func TestAddFileToUpdateAllowsOwnedUpdate(t *testing.T) {
	svc, port := newScoped(application.NewWriteGuard(false, []string{"100"}, nil))
	if _, err := svc.AddFileToUpdate(ctx, "77", "500", "a.txt", []byte("d")); err != nil {
		t.Fatalf("owned update rejected: %v", err)
	}
	if uploads(port.Mutations) != 1 {
		t.Fatalf("mutations = %v", port.Mutations)
	}
}

func TestAddFileToUpdateReadOnly(t *testing.T) {
	svc, port := newScoped(application.NewWriteGuard(true, nil, nil))
	if _, err := svc.AddFileToUpdate(ctx, "77", "500", "a.txt", []byte("d")); !errors.Is(err, application.ErrReadOnly) {
		t.Fatalf("err = %v, want ErrReadOnly", err)
	}
	if uploads(port.Mutations) != 0 {
		t.Fatal("upload reached the port")
	}
}

func TestAddFileToUpdateRejectsMalformedIDs(t *testing.T) {
	svc, port := newScoped(nil)
	for _, bad := range []string{"1; drop", "../x", "5 0 0", strings.Repeat("9", 80)} {
		if _, err := svc.AddFileToUpdate(ctx, "77", bad, "a.txt", []byte("d")); err == nil {
			t.Fatalf("item_id %q accepted", bad)
		}
		if _, err := svc.AddFileToUpdate(ctx, bad, "500", "a.txt", []byte("d")); err == nil {
			t.Fatalf("update_id %q accepted", bad)
		}
	}
	if uploads(port.Mutations) != 0 {
		t.Fatal("malformed input reached the port")
	}
}
