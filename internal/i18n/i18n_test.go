package i18n

import "testing"

func TestTextDefaultAndSwitch(t *testing.T) {
	if got := Normalize(""); got != LangZH {
		t.Errorf("Normalize(\"\") = %q, want %q", got, LangZH)
	}
	if got := Normalize("en"); got != LangEN {
		t.Errorf("Normalize(\"en\") = %q, want %q", got, LangEN)
	}

	zh := Text(LangZH)
	if zh.ServiceState("running") != "运行中" || zh.ServiceStartup("automatic") != "自动" {
		t.Errorf("unexpected zh service labels: %q / %q", zh.ServiceState("running"), zh.ServiceStartup("automatic"))
	}

	en := Text(LangEN)
	if en.ServiceState("running") != "Running" || en.ServiceStartup("automatic") != "Automatic" {
		t.Errorf("unexpected en service labels: %q / %q", en.ServiceState("running"), en.ServiceStartup("automatic"))
	}
}
