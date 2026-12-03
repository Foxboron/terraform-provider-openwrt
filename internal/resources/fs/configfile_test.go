// Copyright https://github.com/Foxboron/terraform-provider-openwrt/graphs/contributors 2025, 2026
// SPDX-License-Identifier: MPL-2.0

package fs_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/foxboron/terraform-provider-openwrt/internal/api/luci"
	"github.com/foxboron/terraform-provider-openwrt/internal/testutil"
	"github.com/foxboron/terraform-provider-openwrt/mocks"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"go.uber.org/mock/gomock"
)

const configFileContent = "config system\n"

func configFileConfig(commit bool) string {
	attr := "true"
	if !commit {
		attr = "false"
	}
	return `
	provider "openwrt" {
		user = "root"
		password = "test"
		remote = "http://test.lan:8080"
	}
	resource "openwrt_configfile" "test" {
		name    = "system"
		content = "config system\n"
		commit  = ` + attr + `
	}`
}

func prepareConfigFileMock(t *testing.T, rpcFactory *mocks.MockRPCFactory, theRPC *mocks.MockRPC) {
	rpcFactory.
		EXPECT().
		Get(gomock.Any(), "http://test.lan:8080", "root", "test", gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _, _ string, _ luci.Timeouts) (luci.RPC, error) {
			t.Logf("Get method called")
			return theRPC, nil
		}).
		AnyTimes()

	theRPC.
		EXPECT().
		Writefile(gomock.Any(), "/etc/config/system", []byte(configFileContent)).
		Return(nil).
		Times(1)

	theRPC.
		EXPECT().
		ReadFile(gomock.Any(), "/etc/config/system").
		Return([]byte(configFileContent), nil).
		AnyTimes()
}

// TestAccConfigFile_DestroyCommitsBeforeRemoving: with commit enabled, destroy settles uci
// changes while the config still exists, then removes the file.
func TestAccConfigFile_DestroyCommitsBeforeRemoving(t *testing.T) {
	os.Setenv("TF_ACC", "1")    //nolint:errcheck
	defer os.Unsetenv("TF_ACC") //nolint:errcheck

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	rpcFactory := mocks.NewMockRPCFactory(ctrl)
	testAccProtoV6ProviderFactories := testutil.TestAccFactories(rpcFactory)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					theRPC := mocks.NewMockRPC(ctrl)
					prepareConfigFileMock(t, rpcFactory, theRPC)

					createCommit := theRPC.
						EXPECT().
						CommitOrRevert(gomock.Any(), "system").
						Return(nil).
						Times(1)

					gomock.InOrder(
						createCommit,
						theRPC.EXPECT().CommitOrRevert(gomock.Any(), "system").Return(nil).Times(1),
						theRPC.EXPECT().RemoveFile(gomock.Any(), "/etc/config/system").Return(nil).Times(1),
					)
				},
				Config: configFileConfig(true),
			},
		},
	})
}

// TestAccConfigFile_DestroyKeepsResourceWhenCommitFails: a failed commit fails the destroy
// and leaves the file in place, so a later destroy can still settle and remove it.
func TestAccConfigFile_DestroyKeepsResourceWhenCommitFails(t *testing.T) {
	os.Setenv("TF_ACC", "1")    //nolint:errcheck
	defer os.Unsetenv("TF_ACC") //nolint:errcheck

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	rpcFactory := mocks.NewMockRPCFactory(ctrl)
	testAccProtoV6ProviderFactories := testutil.TestAccFactories(rpcFactory)
	theRPC := mocks.NewMockRPC(ctrl)
	errCommit := errors.New("commit failed")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					prepareConfigFileMock(t, rpcFactory, theRPC)

					gomock.InOrder(
						theRPC.EXPECT().CommitOrRevert(gomock.Any(), "system").Return(nil).Times(1),
						theRPC.EXPECT().CommitOrRevert(gomock.Any(), "system").Return(errCommit).Times(1),
						theRPC.EXPECT().CommitOrRevert(gomock.Any(), "system").Return(nil).Times(1),
						theRPC.EXPECT().RemoveFile(gomock.Any(), "/etc/config/system").Return(nil).Times(1),
					)
				},
				Config: configFileConfig(true),
			},
			{
				Config:      configFileConfig(true),
				Destroy:     true,
				ExpectError: regexp.MustCompile(errCommit.Error()),
			},
		},
	})
}

// TestAccConfigFile_DestroyWithoutCommitOnlyRemoves: with commit disabled, destroy never
// touches uci.
func TestAccConfigFile_DestroyWithoutCommitOnlyRemoves(t *testing.T) {
	os.Setenv("TF_ACC", "1")    //nolint:errcheck
	defer os.Unsetenv("TF_ACC") //nolint:errcheck

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	rpcFactory := mocks.NewMockRPCFactory(ctrl)
	testAccProtoV6ProviderFactories := testutil.TestAccFactories(rpcFactory)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					theRPC := mocks.NewMockRPC(ctrl)
					prepareConfigFileMock(t, rpcFactory, theRPC)

					theRPC.
						EXPECT().
						RemoveFile(gomock.Any(), "/etc/config/system").
						Return(nil).
						Times(1)
				},
				Config: configFileConfig(false),
			},
		},
	})
}
