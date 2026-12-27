package main

import "testing"

func TestWindowsEmbeddedAppIcons(t *testing.T) {
	instance, _, _ := winGetModule.Call(0)
	for _, size := range []uintptr{16, 32, 48, 256} {
		icon := winResourceIcon(instance, size, size)
		if icon == 0 {
			t.Fatalf("LoadImage failed for the embedded %dpx icon", size)
		}
		winDestroyIcon.Call(icon)
	}
}

func TestWindowsPackagedExclusionMatchesAppID(t *testing.T) {
	excluded := []string{"app:Example_Publisher!Editor"}
	path := `C:\Windows\SystemApps\SharedHost.exe`
	if !winSourceExcluded(path, excluded, "example_publisher!editor") {
		t.Fatal("matched application ID was not excluded")
	}
	if winSourceExcluded(path, excluded, "Example_Publisher!Reader") || winSourceExcluded(path, excluded, "") {
		t.Fatal("a different app sharing the host was excluded")
	}
}
