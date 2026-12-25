package wbrules

import (
	"testing"

	"github.com/wirenboard/wbgong/testutils"
)

type RuleWhenChangedRefreshSuite struct {
	RuleSuiteBase
}

func (s *RuleWhenChangedRefreshSuite) SetupTest() {
	s.SetupSkippingDefs("testrules_when_changed_refresh.js")
}

func (s *RuleWhenChangedRefreshSuite) makeControlsComplete(ctrls ...string) {
	for _, ctrl := range ctrls {
		// the control is incomplete until its type arrives
		s.publish("/devices/somedev/controls/"+ctrl, "1", "somedev/"+ctrl)
		s.Verify("tst -> /devices/somedev/controls/" + ctrl + ": [1] (QoS 1, retained)")

		s.publish("/devices/somedev/controls/"+ctrl+"/meta/type", "temperature", "somedev/"+ctrl)
		s.Verify("tst -> /devices/somedev/controls/" + ctrl + "/meta/type: [temperature] (QoS 1, retained)")
	}
}

func (s *RuleWhenChangedRefreshSuite) TestFunctionAfterControlSurvivesLoadingAnotherFile() {
	s.makeControlsComplete("trigger", "watched")

	s.publish("/devices/somedev/controls/watched", "2", "somedev/watched")
	s.Verify(
		"tst -> /devices/somedev/controls/watched: [2] (QoS 1, retained)",
		"[info] mixedWhenChanged: function = 2",
	)

	s.publish("/devices/somedev/controls/trigger", "2", "somedev/trigger")
	s.Verify(
		"tst -> /devices/somedev/controls/trigger: [2] (QoS 1, retained)",
		"[info] mixedWhenChanged: somedev/trigger = 2",
	)

	// Loading a script refreshes the dependencies of all rules,
	// including the ones of files that were not touched.
	s.Ck("LiveLoadScript()", s.LiveLoadScript("testrules_empty.js"))
	s.Verify("[changed] testrules_empty.js")

	// The first event after the refresh comes from the control
	// listed by name, which fires the rule by itself.
	s.publish("/devices/somedev/controls/trigger", "3", "somedev/trigger")
	s.Verify(
		"tst -> /devices/somedev/controls/trigger: [3] (QoS 1, retained)",
		"[info] mixedWhenChanged: somedev/trigger = 3",
	)

	// The function must still be called when the control it reads changes.
	s.publish("/devices/somedev/controls/watched", "3", "somedev/watched")
	s.Verify(
		"tst -> /devices/somedev/controls/watched: [3] (QoS 1, retained)",
		"[info] mixedWhenChanged: function = 3",
	)
}

func (s *RuleWhenChangedRefreshSuite) TestSecondFunctionSurvivesLoadingAnotherFile() {
	s.makeControlsComplete("first", "second")

	s.publish("/devices/somedev/controls/first", "2", "somedev/first")
	s.Verify(
		"tst -> /devices/somedev/controls/first: [2] (QoS 1, retained)",
		"[info] twoFunctions: 2",
	)

	s.publish("/devices/somedev/controls/second", "2", "somedev/second")
	s.Verify(
		"tst -> /devices/somedev/controls/second: [2] (QoS 1, retained)",
		"[info] twoFunctions: 2",
	)

	s.Ck("LiveLoadScript()", s.LiveLoadScript("testrules_empty.js"))
	s.Verify("[changed] testrules_empty.js")

	// The first event after the refresh changes the value of the first
	// function, which fires the rule by itself.
	s.publish("/devices/somedev/controls/first", "3", "somedev/first")
	s.Verify(
		"tst -> /devices/somedev/controls/first: [3] (QoS 1, retained)",
		"[info] twoFunctions: 3",
	)

	// The second function must still be called when the control it reads changes.
	s.publish("/devices/somedev/controls/second", "3", "somedev/second")
	s.Verify(
		"tst -> /devices/somedev/controls/second: [3] (QoS 1, retained)",
		"[info] twoFunctions: 3",
	)
}

func TestRuleWhenChangedRefreshSuite(t *testing.T) {
	testutils.RunSuites(t,
		new(RuleWhenChangedRefreshSuite),
	)
}
