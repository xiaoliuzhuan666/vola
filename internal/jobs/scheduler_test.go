package jobs

import (
	"testing"
	"time"
)

func TestDefaultSchedulerConfigRequiresOptInForDailySkillLearning(t *testing.T) {
	cfg := DefaultSchedulerConfig()

	if cfg.GenerateDailySkillLearning.Enabled {
		t.Fatal("daily skill learning must be disabled until the user explicitly starts a learning run")
	}
	if cfg.GenerateDailySkillLearning.Interval != 24*time.Hour {
		t.Fatalf("unexpected daily skill learning interval: %s", cfg.GenerateDailySkillLearning.Interval)
	}
}
