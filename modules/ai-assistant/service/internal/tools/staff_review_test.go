package tools

import (
	"strings"
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
)

// The answer is rarely in a page's first lines, and the page is linked.
func TestStaffWikiReadsDeepAndKeepsTheLink(t *testing.T) {
	state := desk()
	state.Staff.Pages = []fakeplatform.Page{{Path: "hr/leave", Title: "Leave", Text: strings.Repeat("About leave in general. ", 60) + "Part-time staff get 12 days."}}
	found, err := Run(t.Context(), member(t, state), "wiki", map[string]string{"words": "leave"})
	if err != nil || !strings.Contains(worded(found), "12 days") || found[0].Params["path"] != "hr/leave" {
		t.Errorf("%v %v", err, worded(found))
	}
}

// The masks for log lines would eat ordinary words. A written-down password
// still never reaches the model.
func TestStaffTextIsNotMaskedLikeALog(t *testing.T) {
	state := desk()
	state.Staff.Pages = []fakeplatform.Page{{Path: "a", Title: "Training", Text: "Training session: Monday at nine. Basic accounting. Ask it@corp.test. Password: Sunny2027"}}
	got := staffRun(t, state, "wiki", map[string]string{"words": "training"})
	has(t, got, "session: Monday", "Basic accounting", "it@corp.test", "Password: [hidden]")
	hasNot(t, got, "Sunny2027")
}

func TestStaffCalendarTimes(t *testing.T) {
	was := time.Local
	time.Local = time.FixedZone("here", -7*3600)
	// A cleanup, not a defer: it runs after the test's server has closed.
	t.Cleanup(func() { time.Local = was })
	state := desk()
	state.Staff.Events = []fakeplatform.Appointment{
		{Title: "Staff meeting", Start: "2027-01-02T09:00:00Z"},
		{Title: "Holiday", Start: "2027-01-05T00:00:00Z", AllDay: true},
	}
	got := staffRun(t, state, "calendar", nil)
	has(t, got, "2027-01-02T02:00:00-07:00", "2027-01-05 (all day): Holiday")
	hasNot(t, got, "2027-01-02T09:00", "2027-01-04")
	none := staffRun(t, state, "calendar", map[string]string{"words": "dentist"})
	has(t, none, "No event with dentist")
	hasNot(t, none, "Nothing in the calendar")
}

// The platform's search wants one unbroken piece of the name.
func TestStaffFilesWithSeveralWords(t *testing.T) {
	state := desk()
	state.Staff.Files = []string{"Shared/Leave-Policy.pdf", "My files/holiday.pdf", "My files/holiday.docx"}
	has(t, staffRun(t, state, "files", map[string]string{"name": "leave policy"}), "Leave-Policy.pdf")
	got := staffRun(t, state, "files", map[string]string{"name": "holiday pdf"})
	has(t, got, "holiday.pdf")
	hasNot(t, got, "holiday.docx", "Leave")
}

// The real page lists only features with their own service, installed or not;
// files, calendar and contacts are named apart.
func TestStaffFeaturesAsThePlatformSaysThem(t *testing.T) {
	state := desk()
	state.Staff.Running["network-devices"] = false
	state.Staff.Denied = []string{"tasks"}
	got := staffRun(t, state, "my_features", nil)
	has(t, got, "Calendar is working", "Contacts is working", "Files is working", "Wiki is working", "Chat is not available", "do not allow Tasks")
	hasNot(t, got, "network", "[problem] Chat")
}

func TestStaffUnreadableBoardIsNotNoTasks(t *testing.T) {
	state := desk()
	state.Fail = map[string]int{"/api/portal/tasks/boards/1": 500}
	got := staffRun(t, state, "tasks", nil)
	has(t, got, "Could not be read")
	hasNot(t, got, "No task is assigned")
}
