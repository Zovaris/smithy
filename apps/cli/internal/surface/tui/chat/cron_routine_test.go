package chat

import (
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// Editing a bot's routine keeps what the form does not show.
func TestEditingARoutineKeepsItsChannel(t *testing.T) {
	was := workflow.Schedule{Name: "digest", Workflow: "task-digest", Cron: "0 9 * * *", TZ: "America/Bogota",
		Task: &workflow.Task{Prompt: "Tell.", Channel: "discord/1", Bot: "ideas"}}
	f := editTaskForm(was)
	f.set("prompt", "Tell more.")
	got, err := f.schedule()
	if err != nil || got.TZ != was.TZ || got.Task.Channel != "discord/1" || got.Task.Bot != "ideas" || got.Task.Prompt != "Tell more." {
		t.Fatalf("%+v %+v %v", got, got.Task, err)
	}
}
