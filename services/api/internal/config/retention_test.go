package config

import "testing"

// Saving visitors' chats must be a deliberate choice: anything that is not a clear number of days means "off".
func TestAssistantRetentionDaysFailsSafeToOff(t *testing.T) {
	for in, want := range map[string]int{
		"": 0, "0": 0, "30": 30, " 45 ": 45, "1": 1, "365": 365,
		"366": 0, "-1": 0, "-30": 0, "abc": 0, "30 days": 0, "1e3": 0, "2.5": 0, "999999999999999999999": 0, "true": 0,
	} {
		t.Setenv("ASSISTANT_RETENTION_DAYS", in)
		if got := Load().AssistantRetentionDays; got != want {
			t.Errorf("ASSISTANT_RETENTION_DAYS=%q: got %d, want %d", in, got, want)
		}
	}
}

func TestAssistantRetentionDaysDefaultIsOff(t *testing.T) {
	t.Setenv("ASSISTANT_RETENTION_DAYS", "")
	if Load().AssistantRetentionDays != 0 {
		t.Fatal("saving chats must be off unless it is switched on")
	}
}
