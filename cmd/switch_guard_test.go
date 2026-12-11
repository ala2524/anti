package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ala2524/anti/internal/db"
	"github.com/ala2524/anti/internal/process"
	"github.com/ala2524/anti/internal/target"
)

func TestCLISwitchRunningIDEGuard(t *testing.T) {
	t.Setenv("ANTI_DATA_DIR", t.TempDir())
	origSwitchOne := switchOneFn
	origGetIDE := getIDEStatusFn
	origKillIDE := killIDEFn
	origStartIDE := startIDEFn
	defer func() {
		switchOneFn = origSwitchOne
		getIDEStatusFn = origGetIDE
		killIDEFn = origKillIDE
		startIDEFn = origStartIDE
	}()

	makeAcc := func() *db.Account {
		return &db.Account{
			ID:        "acc-1",
			Email:     "user@example.com",
			Status:    "active",
			TokenJSON: `{"access_token":"valid-token"}`,
			Token: &db.Token{
				AccessToken:     "valid-token",
				RefreshToken:    "refresh-token",
				ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			},
		}
	}

	t.Run("restartIDE true closes IDE before switch and reopens after", func(t *testing.T) {
		var order []string
		getIDEStatusFn = func() process.IDEAppStatus {
			return process.IDEAppStatus{Running: true, ProcessCount: 2, Available: true}
		}
		killIDEFn = func() error {
			order = append(order, "kill")
			return nil
		}
		switchOneFn = func(acc *db.Account, tgt target.Target) error {
			order = append(order, "switch:"+string(tgt))
			return nil
		}
		startIDEFn = func() error {
			order = append(order, "start")
			return nil
		}

		var out, errOut bytes.Buffer
		err := switchAccountToTargetEx(context.Background(), &out, &errOut, strings.NewReader(""), makeAcc(), target.Agy, true, true, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := strings.Join(order, ",")
		want := "kill,switch:agy,start"
		if got != want {
			t.Fatalf("call order = %q, want %q", got, want)
		}
		if !strings.Contains(out.String(), "Reopened Antigravity") {
			t.Fatalf("expected reopen message in stdout, got: %s", out.String())
		}
	})

	t.Run("restartIDE false warns without killing running IDE", func(t *testing.T) {
		killed := false
		started := false
		switched := false
		getIDEStatusFn = func() process.IDEAppStatus {
			return process.IDEAppStatus{Running: true, ProcessCount: 1, Available: true}
		}
		killIDEFn = func() error {
			killed = true
			return nil
		}
		switchOneFn = func(acc *db.Account, tgt target.Target) error {
			switched = true
			return nil
		}
		startIDEFn = func() error {
			started = true
			return nil
		}

		var out, errOut bytes.Buffer
		err := switchAccountToTargetEx(context.Background(), &out, &errOut, strings.NewReader(""), makeAcc(), target.Agy, true, true, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if killed || started {
			t.Fatalf("expected no kill/start when restartIDE=false (killed=%v started=%v)", killed, started)
		}
		if !switched {
			t.Fatalf("expected switchOneFn to be called")
		}
		if !strings.Contains(out.String(), "--restart-ide") {
			t.Fatalf("expected --restart-ide warning in stdout, got: %s", out.String())
		}
	})

	t.Run("restartIDE true does not kill or start when IDE is not running", func(t *testing.T) {
		killed := false
		started := false
		getIDEStatusFn = func() process.IDEAppStatus {
			return process.IDEAppStatus{Running: false, ProcessCount: 0, Available: true}
		}
		killIDEFn = func() error {
			killed = true
			return nil
		}
		switchOneFn = func(acc *db.Account, tgt target.Target) error {
			return nil
		}
		startIDEFn = func() error {
			started = true
			return nil
		}

		var out, errOut bytes.Buffer
		err := switchAccountToTargetEx(context.Background(), &out, &errOut, strings.NewReader(""), makeAcc(), target.Agy, true, true, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if killed || started {
			t.Fatalf("expected no kill/start when IDE is not running (killed=%v started=%v)", killed, started)
		}
	})
}
