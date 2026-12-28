package wbrules

import (
	"os"
	"testing"

	"github.com/wirenboard/wbgong"
	"github.com/wirenboard/wbgong/testutils"
)

type VirtualCellsStorageSuite struct {
	RuleSuiteBase
	tmpDir string
}

func (s *VirtualCellsStorageSuite) SetupFixture() {
	var err error
	s.tmpDir, err = os.MkdirTemp("", "wbrulestest")
	if err != nil {
		s.FailNow("can't create temp directory")
	}
	wbgong.Debug.Printf("created temp dir %s", s.tmpDir)
}

func (s *VirtualCellsStorageSuite) TearDownFixture() {
	os.RemoveAll(s.tmpDir)
}

func (s *VirtualCellsStorageSuite) SetupTest() {
	s.VdevStorageFile = s.tmpDir + "/test-vcells.db"
	s.SetupSkippingDefs("testrules_vcells_storage.js")
}

func (s *VirtualCellsStorageSuite) TearDownTest() {
	s.RuleSuiteBase.TearDownTest()
}

func (s *VirtualCellsStorageSuite) TestStorage1() {
	// s.publish("/devices/test-trigger/controls/echo/on", "1", "test-trigger/echo")
	// s.Verify(
	// "tst -> /devices/test-trigger/controls/echo/on: [1] (QoS 1)",
	// "driver -> /devices/test-trigger/controls/echo: [1] (QoS 1)",
	// "[info] vdev false, true, false, foo",
	// )
	// s.VerifyEmpty()

	s.publish("/devices/test-trigger/controls/change1/on", "1", "test-trigger/change1",
		"test-vdev/cell1", "test-vdev/cell3", "test-vdev/cellText")
	s.Verify(
		"tst -> /devices/test-trigger/controls/change1/on: [1] (QoS 1)",
		"driver -> /devices/test-trigger/controls/change1: [1] (QoS 1)",
		"driver -> /devices/test-vdev/controls/cell1: [1] (QoS 1, retained)",
		"driver -> /devices/test-vdev/controls/cell3: [1] (QoS 1, retained)",
		"driver -> /devices/test-vdev/controls/cellText: [bar] (QoS 1, retained)",
	)
	s.VerifyEmpty()
}

func (s *VirtualCellsStorageSuite) TestStorage2() {
	// change1 was pressed in TestStorage1; the press must not come back from the values DB
	var change1 string
	s.Ck("access driver", s.driver.Access(func(tx wbgong.DriverTx) error {
		change1 = tx.GetDevice("test-trigger").GetControl("change1").GetRawValue()
		return nil
	}))
	s.Equal("", change1)

	s.publish("/devices/test-trigger/controls/echo/on", "1", "test-trigger/echo")
	s.Verify(
		"tst -> /devices/test-trigger/controls/echo/on: [1] (QoS 1)",
		"driver -> /devices/test-trigger/controls/echo: [1] (QoS 1)",
		"[info] vdev true, true, false, bar",
	)
	s.VerifyEmpty()
}

func TestVirtualCellsStorageSuite(t *testing.T) {
	s := new(VirtualCellsStorageSuite)
	s.SetupFixture()
	defer s.TearDownFixture()
	testutils.RunSuites(t, s)
}
