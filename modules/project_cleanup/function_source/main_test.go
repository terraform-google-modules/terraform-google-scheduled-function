// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package project_cleanup

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"google.golang.org/api/accesscontextmanager/v1"
	cloudresourcemanager2 "google.golang.org/api/cloudresourcemanager/v2"
	cloudresourcemanager3 "google.golang.org/api/cloudresourcemanager/v3"
)

func TestGetListFromEnvAsMap_Parsing(t *testing.T) {
	envKey := "TEST_EXCLUDED_FOLDERS"
	t.Setenv(envKey, `["1234567890", "folders/9876543210", " 1122334455 "]`)

	result := getListFromEnvAsMap(envKey)

	expectedKeys := []string{
		"folders/1234567890",
		"folders/9876543210",
		"folders/1122334455",
	}

	for _, k := range expectedKeys {
		if !result[k] {
			t.Errorf("Expected key %q to be true in result map, got false", k)
		}
	}

	if len(result) != len(expectedKeys) {
		t.Errorf("Expected map length %d, got %d", len(expectedKeys), len(result))
	}
}

func TestGetListFromEnvAsMap_Empty(t *testing.T) {
	envKey := "TEST_EMPTY_EXCLUDED_FOLDERS"
	if err := os.Unsetenv(envKey); err != nil {
		t.Fatalf("Failed to unset %s: %v", envKey, err)
	}

	result := getListFromEnvAsMap(envKey)
	if len(result) != 0 {
		t.Errorf("Expected empty map for unset env var, got length %d", len(result))
	}
}

func TestGetListFromEnvAsMap_InvalidFolderID(t *testing.T) {
	if os.Getenv("BE_CRASHER") == "1" {
		envKey := "TEST_INVALID_FOLDER_ID"
		_ = os.Setenv(envKey, `["invalid-folder-id"]`)
		getListFromEnvAsMap(envKey)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetListFromEnvAsMap_InvalidFolderID")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1")
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for invalid folder ID", err)
}

func TestGetListFromEnvAsMap_MalformedJSON(t *testing.T) {
	if os.Getenv("BE_CRASHER") == "1" {
		envKey := "TEST_MALFORMED_JSON"
		_ = os.Setenv(envKey, `["1234567890"`)
		getListFromEnvAsMap(envKey)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetListFromEnvAsMap_MalformedJSON")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1")
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for malformed JSON", err)
}

func TestProcessFolderTree_NestedFolderExclusion(t *testing.T) {
	// Set up exclusion map
	testExclusionMap := map[string]bool{
		"folders/300": true,
	}

	// Mock folder structure:
	// root (100) -> parentWithExcluded (200) -> ancestorNotDirectChild (250) -> excludedFolder (300)
	//            -> parentClean (400)        -> cleanGrandchild (500)
	folders := map[string]*cloudresourcemanager2.Folder{
		"folders/100": {Name: "folders/100", Parent: "organizations/1"},
		"folders/200": {Name: "folders/200", Parent: "folders/100"},
		"folders/250": {Name: "folders/250", Parent: "folders/200"},
		"folders/300": {Name: "folders/300", Parent: "folders/250"},
		"folders/400": {Name: "folders/400", Parent: "folders/100"},
		"folders/500": {Name: "folders/500", Parent: "folders/400"},
	}

	tree := map[string][]*cloudresourcemanager2.Folder{
		"folders/100": {folders["folders/200"], folders["folders/400"]},
		"folders/200": {folders["folders/250"]},
		"folders/250": {folders["folders/300"]},
		"folders/300": {},
		"folders/400": {folders["folders/500"]},
		"folders/500": {},
	}

	var deletedFolders []string
	var projectsRemovedFrom []string

	mockListSubfolders := func(folderId string) ([]*cloudresourcemanager2.Folder, error) {
		return tree[folderId], nil
	}
	mockRemoveProjects := func(folderId string) {
		projectsRemovedFrom = append(projectsRemovedFrom, folderId)
	}
	mockDeleteFolder := func(folder *cloudresourcemanager2.Folder) {
		deletedFolders = append(deletedFolders, folder.Name)
	}
	mockAgeFilter := func(folder *cloudresourcemanager2.Folder) bool {
		return true // all folders meet age requirement
	}

	hasExcluded := processFolderTree(
		folders["folders/100"],
		testExclusionMap,
		"folders/100",
		mockListSubfolders,
		mockRemoveProjects,
		mockDeleteFolder,
		mockAgeFilter,
	)

	// 1. Root must report hasExcluded == true because of branch 200 -> 250 -> 300
	if !hasExcluded {
		t.Errorf("Expected root folder tree to return hasExcludedDescendant = true, got false")
	}

	// 2. Only folders/500 should be deleted:
	// - 100: root folder -> protected (folder.Name == normalizedRootId)
	// - 200: direct child of root AND ancestor of excluded 300 -> protected (folder.Parent == normalizedRootId && hasExcludedDescendant)
	// - 250: ancestor of excluded 300 (not direct child of root) -> protected (hasExcludedDescendant)
	// - 300: excluded folder -> protected (in testExclusionMap)
	// - 400: direct child of root -> protected (folder.Parent == normalizedRootId)
	// - 500: grandchild under clean branch 400 -> DELETED
	if len(deletedFolders) != 1 || deletedFolders[0] != "folders/500" {
		t.Errorf("Expected deletedFolders to be ['folders/500'], got %v", deletedFolders)
	}

	// 3. Projects should never be removed from the excluded folder (folders/300)
	for _, folderId := range projectsRemovedFrom {
		if testExclusionMap[folderId] {
			t.Errorf("Did not expect projects to be removed from excluded folder %q", folderId)
		}
	}
}

func TestGetAccessPolicyNameOrTerminateExecution_Valid(t *testing.T) {
	t.Setenv("ACCESS_POLICY_NAME", "123456789012")
	name := getAccessPolicyNameOrTerminateExecution()
	if name != "accessPolicies/123456789012" {
		t.Errorf("Expected 'accessPolicies/123456789012', got %q", name)
	}

	t.Setenv("ACCESS_POLICY_NAME", "accessPolicies/987654321098")
	name = getAccessPolicyNameOrTerminateExecution()
	if name != "accessPolicies/987654321098" {
		t.Errorf("Expected 'accessPolicies/987654321098', got %q", name)
	}

	t.Setenv("ACCESS_POLICY_NAME", "  555666777888  ")
	name = getAccessPolicyNameOrTerminateExecution()
	if name != "accessPolicies/555666777888" {
		t.Errorf("Expected 'accessPolicies/555666777888', got %q", name)
	}
}

func TestGetAccessPolicyNameOrTerminateExecution_EmptyWhenDisabled(t *testing.T) {
	t.Setenv("ACCESS_POLICY_NAME", "")
	// When cleanUpEmptyPerimeters and cleanUpStaleAccessLevels are false in global var
	name := getAccessPolicyNameOrTerminateExecution()
	if name != "" {
		t.Errorf("Expected empty string when disabled, got %q", name)
	}
}

func TestGetAccessPolicyNameOrTerminateExecution_EmptyWhenEnabled(t *testing.T) {
	if os.Getenv("BE_CRASHER") == "1" {
		_ = os.Setenv("ACCESS_POLICY_NAME", "")
		getAccessPolicyNameOrTerminateExecution()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetAccessPolicyNameOrTerminateExecution_EmptyWhenEnabled")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1", "CLEAN_UP_EMPTY_PERIMETERS=true", "ACCESS_POLICY_NAME=")
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure when ACCESS_POLICY_NAME is empty and cleanup is enabled", err)
}

func TestGetAccessPolicyNameOrTerminateExecution_Invalid(t *testing.T) {
	if os.Getenv("BE_CRASHER") == "1" {
		_ = os.Setenv("ACCESS_POLICY_NAME", "invalid-policy-name")
		getAccessPolicyNameOrTerminateExecution()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetAccessPolicyNameOrTerminateExecution_Invalid")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1")
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for invalid access policy name", err)
}

func TestParseResourceCreationTime(t *testing.T) {
	flags := []string{"tftest", "ci-cleanup"}

	// 1. Valid flag + RFC3339 timestamp
	desc := "tftest_2026-12-10T15:04:05Z"
	parsedTime, ok := parseResourceCreationTime(desc, flags)
	if !ok {
		t.Errorf("Expected parseResourceCreationTime to succeed for %q", desc)
	}
	expectedTime, _ := time.Parse(time.RFC3339, "2026-12-10T15:04:05Z")
	if !parsedTime.Equal(expectedTime) {
		t.Errorf("Expected time %v, got %v", expectedTime, parsedTime)
	}

	// 2. Second flag match
	desc2 := "ci-cleanup_2026-12-11T10:00:00Z"
	parsedTime2, ok := parseResourceCreationTime(desc2, flags)
	if !ok {
		t.Errorf("Expected parseResourceCreationTime to succeed for %q", desc2)
	}
	expectedTime2, _ := time.Parse(time.RFC3339, "2026-12-11T10:00:00Z")
	if !parsedTime2.Equal(expectedTime2) {
		t.Errorf("Expected time %v, got %v", expectedTime2, parsedTime2)
	}

	// 3. Invalid timestamp string
	descInvalid := "tftest_not-a-timestamp"
	_, ok = parseResourceCreationTime(descInvalid, flags)
	if ok {
		t.Errorf("Expected parseResourceCreationTime to fail for invalid timestamp %q", descInvalid)
	}

	// 4. Flag without matching prefix
	descOther := "other_2026-12-10T15:04:05Z"
	_, ok = parseResourceCreationTime(descOther, flags)
	if ok {
		t.Errorf("Expected parseResourceCreationTime to fail for unmatched flag %q", descOther)
	}

	// 5. Empty description
	_, ok = parseResourceCreationTime("", flags)
	if ok {
		t.Errorf("Expected parseResourceCreationTime to fail for empty description")
	}

	// 6. Empty flags list
	_, ok = parseResourceCreationTime(desc, []string{})
	if ok {
		t.Errorf("Expected parseResourceCreationTime to fail for empty flags list")
	}
}

func TestResourcesDoNotExist(t *testing.T) {
	// 1. Empty resources list -> returns true (empty is considered gone)
	if !resourcesDoNotExist(nil, nil) {
		t.Errorf("Expected resourcesDoNotExist(nil) to return true, got false")
	}
	if !resourcesDoNotExist([]string{}, nil) {
		t.Errorf("Expected resourcesDoNotExist([]) to return true, got false")
	}

	// 2. Non-project resource (e.g. VPC network) -> treated as existing (returns false for safety)
	vpcResource := "//compute.googleapis.com/projects/my-project/global/networks/my-vpc"
	if resourcesDoNotExist([]string{vpcResource}, nil) {
		t.Errorf("Expected non-project resource to return false (treated as existing), got true")
	}

	// 3. Mixed resources containing non-project -> returns false
	mixedResources := []string{"projects/1234567890", vpcResource}
	if resourcesDoNotExist(mixedResources, nil) {
		t.Errorf("Expected mixed resources with non-project to return false, got true")
	}

	// 4. Projects deleted (search returns 0 active projects) -> returns true
	mockSearchEmpty := func(query string) ([]*cloudresourcemanager3.Project, error) {
		return []*cloudresourcemanager3.Project{}, nil
	}
	if !resourcesDoNotExist([]string{"projects/1234567890", "projects/9876543210"}, mockSearchEmpty) {
		t.Errorf("Expected resourcesDoNotExist to return true when search returns 0 projects, got false")
	}

	// 5. Projects still active (search returns active project) -> returns false
	mockSearchActive := func(query string) ([]*cloudresourcemanager3.Project, error) {
		return []*cloudresourcemanager3.Project{
			{ProjectId: "active-proj-1", State: "ACTIVE"},
		}, nil
	}
	if resourcesDoNotExist([]string{"projects/1234567890"}, mockSearchActive) {
		t.Errorf("Expected resourcesDoNotExist to return false when search returns active project, got true")
	}

	// 6. Search error -> returns false (fail-safe)
	mockSearchError := func(query string) ([]*cloudresourcemanager3.Project, error) {
		return nil, errors.New("API search failure")
	}
	if resourcesDoNotExist([]string{"projects/1234567890"}, mockSearchError) {
		t.Errorf("Expected resourcesDoNotExist to return false on search error, got true")
	}
}

func TestIsAccessLevelInUse(t *testing.T) {
	perimeters := []*accesscontextmanager.ServicePerimeter{
		{
			Name: "accessPolicies/123/servicePerimeters/perim1",
			Status: &accesscontextmanager.ServicePerimeterConfig{
				AccessLevels: []string{
					"accessPolicies/123/accessLevels/level_in_status",
				},
			},
			Spec: &accesscontextmanager.ServicePerimeterConfig{
				AccessLevels: []string{
					"accessPolicies/123/accessLevels/level_in_spec",
				},
			},
		},
		{
			Name:   "accessPolicies/123/servicePerimeters/empty_perim",
			Status: nil,
			Spec:   nil,
		},
	}

	// 1. Level in Status -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_status", perimeters) {
		t.Errorf("Expected level_in_status to be reported as in use, got false")
	}

	// 2. Level in Spec -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_spec", perimeters) {
		t.Errorf("Expected level_in_spec to be reported as in use, got false")
	}

	// 3. Level not in any perimeter -> stale / not in use (false)
	if isAccessLevelInUse("accessPolicies/123/accessLevels/stale_level", perimeters) {
		t.Errorf("Expected stale_level to be reported as not in use, got true")
	}

	// 4. Empty perimeters slice -> not in use (false)
	if isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_status", nil) {
		t.Errorf("Expected nil perimeters to return false, got true")
	}
}

func TestCanReleaseXpnHost(t *testing.T) {
	// 1. Empty list of service projects -> can release (true)
	if !canReleaseXpnHost(nil, nil) {
		t.Errorf("Expected canReleaseXpnHost(nil) to return true, got false")
	}
	if !canReleaseXpnHost([]string{}, nil) {
		t.Errorf("Expected canReleaseXpnHost([]) to return true, got false")
	}

	// 2. All service projects deleted / inactive -> can release (true)
	mockAllInactive := func(projectId string) (bool, error) {
		return false, nil
	}
	if !canReleaseXpnHost([]string{"service-proj-1", "service-proj-2"}, mockAllInactive) {
		t.Errorf("Expected canReleaseXpnHost to return true when all service projects are inactive, got false")
	}

	// 3. One or more service projects still active -> cannot release (false)
	mockOneActive := func(projectId string) (bool, error) {
		if projectId == "service-proj-2" {
			return true, nil
		}
		return false, nil
	}
	if canReleaseXpnHost([]string{"service-proj-1", "service-proj-2"}, mockOneActive) {
		t.Errorf("Expected canReleaseXpnHost to return false when a service project is active, got true")
	}

	// 4. Error querying service project status -> fail-safe cannot release (false)
	mockQueryError := func(projectId string) (bool, error) {
		return false, errors.New("API error checking project")
	}
	if canReleaseXpnHost([]string{"service-proj-1"}, mockQueryError) {
		t.Errorf("Expected canReleaseXpnHost to return false on query error (fail-safe), got true")
	}
}
