package tasks

import (
	"testing"

	"github.com/google/uuid"
)

func TestTShirtMappingAndRollup(t *testing.T) {
	if pts, ok := ParseStoryPointInput("XL"); !ok || pts != 8 {
		t.Fatalf("expected XL=8, got %d (%v)", pts, ok)
	}
	if pts, ok := ParseStoryPointInput("xs"); !ok || pts != 1 {
		t.Fatalf("expected xs=1, got %d (%v)", pts, ok)
	}

	statusID := uuid.New()
	parentID := uuid.New()
	sub1 := 2
	sub2 := 3
	standalone := 5

	list := []Task{
		{ID: parentID, StatusID: statusID, StoryPoints: nil},
		{ID: uuid.New(), ParentTaskID: &parentID, StatusID: statusID, StoryPoints: &sub1},
		{ID: uuid.New(), ParentTaskID: &parentID, StatusID: statusID, StoryPoints: &sub2},
		{ID: uuid.New(), StatusID: statusID, StoryPoints: &standalone},
	}

	rollup := ComputeColumnRollup(list)
	sum := rollup[statusID.String()]
	if sum.TaskCount != 4 || sum.TotalPoints != 10 {
		t.Fatalf("expected count=4 total=10, got %+v", sum)
	}
}
