package i18n

import (
	"testing"

	"tiny-rtsp/internal/settings"
)

func TestTranslationsComplete(t *testing.T) {
	for k := range en {
		if zh[k] == "" {
			t.Errorf("missing zh translation for key %q", k)
		}
		if T(settings.LangZH, k) == "" || T(settings.LangEN, k) == "" {
			t.Errorf("empty translation for key %q", k)
		}
	}
	for k := range zh {
		if en[k] == "" {
			t.Errorf("missing en translation for key %q", k)
		}
	}
}
