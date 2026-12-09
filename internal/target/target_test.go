package target

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in      string
		want    Target
		wantErr bool
	}{
		{"", All, false},
		{"  ALL ", All, false},
		{"both", All, false},
		{"*", All, false},
		{"ide", IDE, false},
		{"IDE", IDE, false},
		{"antigravity-ide", IDE, false},
		{"antigravity_ide", IDE, false},
		{"antigravity ide", IDE, false},
		{"desktop", IDE, false},
		{"agy", Agy, false},
		{"cli", Agy, false},
		{"antigravity-cli", Agy, false},
		{"antigravity_cli", Agy, false},
		{"bogus", "", true},
	}
	for _, tc := range cases {
		got, err := Parse(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("Parse(%q) error = %v, wantErr = %v", tc.in, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExpandAndHelpers(t *testing.T) {
	if got := Expand(All); !slices.Equal(got, []Target{Agy, IDE}) {
		t.Errorf("Expand(All) = %v, want [agy ide]", got)
	}
	if got := Expand(IDE); !slices.Equal(got, []Target{IDE}) {
		t.Errorf("Expand(IDE) = %v, want [ide]", got)
	}
	if got := Expand(Agy); !slices.Equal(got, []Target{Agy}) {
		t.Errorf("Expand(Agy) = %v, want [agy]", got)
	}
	if got := Expand(Target("")); got != nil {
		t.Errorf("Expand(\"\") = %v, want nil", got)
	}
	if got := Expand(Target("invalid")); got != nil {
		t.Errorf("Expand(invalid) = %v, want nil", got)
	}

	if !Valid(IDE) || !Valid(Agy) || !Valid(All) || Valid(Target("x")) {
		t.Error("unexpected Valid() result")
	}
	if !UsesCredentialStore(Agy) || UsesCredentialStore(IDE) {
		t.Error("unexpected UsesCredentialStore() result")
	}
	if !UsesSQLiteInject(IDE) || UsesSQLiteInject(Agy) {
		t.Error("unexpected UsesSQLiteInject() result")
	}
	if !RestartsProcess(IDE) || RestartsProcess(Agy) {
		t.Error("unexpected RestartsProcess() result")
	}
	if Label(IDE) == "" || Label(Agy) == "" || Label(All) == "" {
		t.Error("Label() returned empty")
	}
	if got := SettingKey(IDE); got != "active_cloud_account.ide" {
		t.Errorf("SettingKey(IDE) = %q", got)
	}
}
