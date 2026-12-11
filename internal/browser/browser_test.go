package browser

import (
	"slices"
	"testing"
)

func TestParseChromiumLocalState(t *testing.T) {
	raw := []byte(`{
		"profile": {
			"info_cache": {
				"Default": {"name": "Kişisel", "user_name": "main@gmail.com"},
				"Profile 4": {"name": "Muro", "user_name": "muroopolat@gmail.com"},
				"Profile 9": {"name": "Boş Profil", "user_name": ""},
				"Guest Profile": {"name": "Guest", "user_name": ""},
				"Profile 10": {"name": "Temp", "is_ephemeral": true, "user_name": "tmp@gmail.com"}
			}
		}
	}`)

	profiles, err := ParseChromiumLocalState(raw, "chrome", "Google Chrome")
	if err != nil {
		t.Fatalf("ParseChromiumLocalState: %v", err)
	}
	if len(profiles) != 3 {
		t.Fatalf("expected 3 non-guest/non-ephemeral profiles, got %d: %+v", len(profiles), profiles)
	}
	if profiles[0].ProfileDir != "Default" || profiles[0].Email != "main@gmail.com" {
		t.Fatalf("expected Default first, got %+v", profiles[0])
	}
	if profiles[1].ProfileDir != "Profile 4" || profiles[1].Email != "muroopolat@gmail.com" {
		t.Fatalf("expected Profile 4 second, got %+v", profiles[1])
	}
	if profiles[2].ProfileDir != "Profile 9" || profiles[2].Email != "" {
		t.Fatalf("expected empty-email profile last, got %+v", profiles[2])
	}
}

func TestBuildLaunchArgs(t *testing.T) {
	got := BuildLaunchArgs("chrome", "Profile 4", false, "https://accounts.google.com/o/oauth2/v2/auth")
	want := []string{"--profile-directory=Profile 4", "https://accounts.google.com/o/oauth2/v2/auth"}
	if !slices.Equal(got, want) {
		t.Fatalf("chrome profile args = %v, want %v", got, want)
	}

	gotEdge := BuildLaunchArgs("edge", "Default", true, "https://one.google.com/")
	wantEdge := []string{"--profile-directory=Default", "--inprivate", "https://one.google.com/"}
	if !slices.Equal(gotEdge, wantEdge) {
		t.Fatalf("edge incognito args = %v, want %v", gotEdge, wantEdge)
	}

	gotFF := BuildLaunchArgs("firefox", "", true, "https://gemini.google.com/")
	wantFF := []string{"-private-window", "https://gemini.google.com/"}
	if !slices.Equal(gotFF, wantFF) {
		t.Fatalf("firefox private args = %v, want %v", gotFF, wantFF)
	}
}

func TestValidateHTTPURL(t *testing.T) {
	if _, err := ValidateHTTPURL("file:///C:/Windows/calc.exe"); err == nil {
		t.Fatal("expected file URL rejected")
	}
	if _, err := ValidateHTTPURL("javascript:alert(1)"); err == nil {
		t.Fatal("expected javascript URL rejected")
	}
	u, err := ValidateHTTPURL("https://accounts.google.com/ServiceLogin")
	if err != nil || u != "https://accounts.google.com/ServiceLogin" {
		t.Fatalf("expected valid https URL, got %q err=%v", u, err)
	}
}
