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
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/accesscontextmanager/v1"
	cloudresourcemanager2 "google.golang.org/api/cloudresourcemanager/v2"
	cloudresourcemanager3 "google.golang.org/api/cloudresourcemanager/v3"
	"google.golang.org/api/googleapi"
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
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		expectedErr := "Invalid folder id [invalid-folder-id]"
		if !strings.Contains(string(out), expectedErr) {
			t.Fatalf("Process failed as expected, but output %q did not contain %q", string(out), expectedErr)
		}
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for invalid folder ID. Output: %s", err, string(out))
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
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		expectedErr := "Failed to get list from [TEST_MALFORMED_JSON]"
		if !strings.Contains(string(out), expectedErr) {
			t.Fatalf("Process failed as expected, but output %q did not contain %q", string(out), expectedErr)
		}
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for malformed JSON. Output: %s", err, string(out))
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
		cleanUpEmptyPerimeters = true
		_ = os.Setenv("ACCESS_POLICY_NAME", "")
		getAccessPolicyNameOrTerminateExecution()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetAccessPolicyNameOrTerminateExecution_EmptyWhenEnabled")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1")
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		expectedErr := "If perimeter or access level clean up is enabled, access policy name should not be empty"
		if !strings.Contains(string(out), expectedErr) {
			t.Fatalf("Process failed as expected, but output %q did not contain %q", string(out), expectedErr)
		}
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure when ACCESS_POLICY_NAME is empty and cleanup is enabled. Output: %s", err, string(out))
}

func TestGetAccessPolicyNameOrTerminateExecution_Invalid(t *testing.T) {
	if os.Getenv("BE_CRASHER") == "1" {
		_ = os.Setenv("ACCESS_POLICY_NAME", "invalid-policy-name")
		getAccessPolicyNameOrTerminateExecution()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestGetAccessPolicyNameOrTerminateExecution_Invalid")
	cmd.Env = append(os.Environ(), "BE_CRASHER=1")
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok && !e.Success() {
		expectedErr := "Invalid access policy name [invalid-policy-name]"
		if !strings.Contains(string(out), expectedErr) {
			t.Fatalf("Process failed as expected, but output %q did not contain %q", string(out), expectedErr)
		}
		return // Exited with failure as expected (fail-closed)
	}
	t.Fatalf("Process ran with err %v, expected exit status failure for invalid access policy name. Output: %s", err, string(out))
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

func TestIsProjectPresent(t *testing.T) {
	expectName := func(get func(name string) (*cloudresourcemanager3.Project, error)) func(name string) (*cloudresourcemanager3.Project, error) {
		return func(name string) (*cloudresourcemanager3.Project, error) {
			if name != "projects/123456" {
				t.Errorf("Expected Get to be called with %q, got %q", "projects/123456", name)
			}
			return get(name)
		}
	}

	// 1. 404 Not Found -> present = false, err = nil
	mockGet404 := func(name string) (*cloudresourcemanager3.Project, error) {
		return nil, &googleapi.Error{Code: 404, Message: "Not Found"}
	}
	present, err := isProjectPresent("projects/123456", expectName(mockGet404))
	if err != nil || present {
		t.Errorf("Expected isProjectPresent to return (false, nil) on 404, got (%v, %v)", present, err)
	}

	// 2. ACTIVE project -> present = true, err = nil
	mockGetActive := func(name string) (*cloudresourcemanager3.Project, error) {
		return &cloudresourcemanager3.Project{ProjectId: "active-proj", State: "ACTIVE"}, nil
	}
	present, err = isProjectPresent("projects/123456", expectName(mockGetActive))
	if err != nil || !present {
		t.Errorf("Expected isProjectPresent to return (true, nil) for ACTIVE project, got (%v, %v)", present, err)
	}

	// 3. DELETE_REQUESTED project -> present = false, err = nil
	mockGetDeleteRequested := func(name string) (*cloudresourcemanager3.Project, error) {
		return &cloudresourcemanager3.Project{ProjectId: "deleting-proj", State: "DELETE_REQUESTED"}, nil
	}
	present, err = isProjectPresent("projects/123456", expectName(mockGetDeleteRequested))
	if err != nil || present {
		t.Errorf("Expected isProjectPresent to return (false, nil) for DELETE_REQUESTED project, got (%v, %v)", present, err)
	}

	// 4. 403 Forbidden -> fail-safe: present = true, err != nil
	mockGet403 := func(name string) (*cloudresourcemanager3.Project, error) {
		return nil, &googleapi.Error{Code: 403, Message: "Permission Denied"}
	}
	present, err = isProjectPresent("projects/123456", expectName(mockGet403))
	if err == nil || !present {
		t.Errorf("Expected isProjectPresent to return (true, err) on 403, got (%v, %v)", present, err)
	}

	// 5. Generic error -> fail-safe: present = true, err != nil
	mockGetGenericErr := func(name string) (*cloudresourcemanager3.Project, error) {
		return nil, errors.New("network timeout")
	}
	present, err = isProjectPresent("projects/123456", expectName(mockGetGenericErr))
	if err == nil || !present {
		t.Errorf("Expected isProjectPresent to return (true, err) on generic error, got (%v, %v)", present, err)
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
	mockIsPresentFalse := func(resource string) (bool, error) {
		return false, nil
	}
	mixedResources := []string{"projects/1234567890", vpcResource}
	if resourcesDoNotExist(mixedResources, mockIsPresentFalse) {
		t.Errorf("Expected mixed resources with non-project to return false, got true")
	}

	// 4. Projects deleted (isPresent returns false, nil) -> returns true, verifies all project resources were checked
	var checkedResources []string
	mockIsPresent := func(resource string) (bool, error) {
		checkedResources = append(checkedResources, resource)
		return false, nil
	}
	inputProjects := []string{"projects/1234567890", "projects/9876543210"}
	if !resourcesDoNotExist(inputProjects, mockIsPresent) {
		t.Errorf("Expected resourcesDoNotExist to return true when all projects are gone, got false")
	}
	if !reflect.DeepEqual(checkedResources, inputProjects) {
		t.Errorf("Expected checked resources %v, got %v", inputProjects, checkedResources)
	}

	// 5. Project still active (isPresent returns true, nil) -> returns false
	mockIsPresentTrue := func(resource string) (bool, error) {
		return true, nil
	}
	if resourcesDoNotExist([]string{"projects/1234567890"}, mockIsPresentTrue) {
		t.Errorf("Expected resourcesDoNotExist to return false when project is active, got true")
	}

	// 6. Project check error -> returns false (fail-safe)
	mockIsPresentError := func(resource string) (bool, error) {
		return true, errors.New("API get failure")
	}
	if resourcesDoNotExist([]string{"projects/1234567890"}, mockIsPresentError) {
		t.Errorf("Expected resourcesDoNotExist to return false on check error, got true")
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
				IngressPolicies: []*accesscontextmanager.IngressPolicy{
					{
						IngressFrom: &accesscontextmanager.IngressFrom{
							Sources: []*accesscontextmanager.IngressSource{
								{
									AccessLevel: "accessPolicies/123/accessLevels/level_in_ingress",
								},
							},
						},
					},
				},
			},
			Spec: &accesscontextmanager.ServicePerimeterConfig{
				AccessLevels: []string{
					"accessPolicies/123/accessLevels/level_in_spec",
				},
				EgressPolicies: []*accesscontextmanager.EgressPolicy{
					{
						EgressFrom: &accesscontextmanager.EgressFrom{
							Sources: []*accesscontextmanager.EgressSource{
								{
									AccessLevel: "accessPolicies/123/accessLevels/level_in_egress",
								},
							},
						},
					},
				},
			},
		},
		{
			Name:   "accessPolicies/123/servicePerimeters/empty_perim",
			Status: nil,
			Spec:   nil,
		},
	}

	allAccessLevels := []*accesscontextmanager.AccessLevel{
		{
			Name: "accessPolicies/123/accessLevels/parent_level",
			Basic: &accesscontextmanager.BasicLevel{
				Conditions: []*accesscontextmanager.Condition{
					{
						RequiredAccessLevels: []string{
							"accessPolicies/123/accessLevels/level_in_required",
						},
					},
				},
			},
		},
		{
			Name:  "accessPolicies/123/accessLevels/stale_level",
			Basic: nil,
		},
	}

	// 1. Level in Status.AccessLevels -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_status", perimeters, allAccessLevels) {
		t.Errorf("Expected level_in_status to be reported as in use, got false")
	}

	// 2. Level in Spec.AccessLevels -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_spec", perimeters, allAccessLevels) {
		t.Errorf("Expected level_in_spec to be reported as in use, got false")
	}

	// 3. Level in IngressPolicy Sources -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_ingress", perimeters, allAccessLevels) {
		t.Errorf("Expected level_in_ingress to be reported as in use, got false")
	}

	// 4. Level in EgressPolicy Sources -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_egress", perimeters, allAccessLevels) {
		t.Errorf("Expected level_in_egress to be reported as in use, got false")
	}

	// 5. Level in another AccessLevel's RequiredAccessLevels -> in use (true)
	if !isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_required", perimeters, allAccessLevels) {
		t.Errorf("Expected level_in_required to be reported as in use, got false")
	}

	// 6. Level not in any perimeter or required list -> stale / not in use (false)
	if isAccessLevelInUse("accessPolicies/123/accessLevels/stale_level", perimeters, allAccessLevels) {
		t.Errorf("Expected stale_level to be reported as not in use, got true")
	}

	// 7. Empty slices -> not in use (false)
	if isAccessLevelInUse("accessPolicies/123/accessLevels/level_in_status", nil, nil) {
		t.Errorf("Expected nil slices to return false, got true")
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

func TestCanDeleteScopedPolicy(t *testing.T) {
	tests := []struct {
		name           string
		scopes         []string
		isResourceGone func(string) bool
		expected       bool
	}{
		{
			name:   "root org policy with empty scopes is never deleted",
			scopes: []string{},
			isResourceGone: func(scope string) bool {
				return true
			},
			expected: false,
		},
		{
			name:   "scoped policy with single deleted folder scope is deleted",
			scopes: []string{"folders/123456789"},
			isResourceGone: func(scope string) bool {
				return scope == "folders/123456789"
			},
			expected: true,
		},
		{
			name:   "scoped policy with single deleted project scope is deleted",
			scopes: []string{"projects/123456789012"},
			isResourceGone: func(scope string) bool {
				return scope == "projects/123456789012"
			},
			expected: true,
		},
		{
			name:   "scoped policy with multiple deleted scopes is deleted",
			scopes: []string{"folders/111", "projects/222", "folders/333"},
			isResourceGone: func(scope string) bool {
				return true
			},
			expected: true,
		},
		{
			name:   "scoped policy with one active scope and one deleted scope is retained",
			scopes: []string{"folders/111", "projects/222"},
			isResourceGone: func(scope string) bool {
				return scope == "folders/111" // projects/222 is active (false)
			},
			expected: false,
		},
		{
			name:   "scoped policy with all active scopes is retained",
			scopes: []string{"folders/111", "folders/222"},
			isResourceGone: func(scope string) bool {
				return false
			},
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := canDeleteScopedPolicy(tc.scopes, tc.isResourceGone)
			if got != tc.expected {
				t.Errorf("canDeleteScopedPolicy(%v) = %v, expected %v", tc.scopes, got, tc.expected)
			}
		})
	}
}

func TestIsScopeResourceGone(t *testing.T) {
	tests := []struct {
		name                     string
		scope                    string
		getFolderState           func(string) (string, error)
		isProjectDeleteRequested func(string) bool
		expected                 bool
	}{
		{
			name:  "folder with DELETE_REQUESTED state returns true",
			scope: "folders/123",
			getFolderState: func(id string) (string, error) {
				return "DELETE_REQUESTED", nil
			},
			expected: true,
		},
		{
			name:  "folder with ACTIVE state returns false",
			scope: "folders/123",
			getFolderState: func(id string) (string, error) {
				return "ACTIVE", nil
			},
			expected: false,
		},
		{
			name:  "folder API error returns false (fail-safe)",
			scope: "folders/123",
			getFolderState: func(id string) (string, error) {
				return "", errors.New("API failure")
			},
			expected: false,
		},
		{
			name:  "project in DELETE_REQUESTED state returns true",
			scope: "projects/456",
			isProjectDeleteRequested: func(num string) bool {
				return num == "456"
			},
			expected: true,
		},
		{
			name:  "project active returns false",
			scope: "projects/456",
			isProjectDeleteRequested: func(num string) bool {
				return false
			},
			expected: false,
		},
		{
			name:     "unrecognized scope prefix returns false",
			scope:    "organizations/789",
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isScopeResourceGone(tc.scope, tc.getFolderState, tc.isProjectDeleteRequested)
			if got != tc.expected {
				t.Errorf("isScopeResourceGone(%q) = %v, expected %v", tc.scope, got, tc.expected)
			}
		})
	}
}

func TestProcessScopedAccessPolicies(t *testing.T) {
	policies := []*accesscontextmanager.AccessPolicy{
		{Name: "accessPolicies/1", Title: "ci-orphaned", Scopes: []string{"folders/1"}},
		{Name: "accessPolicies/2", Title: "prod-orphaned", Scopes: []string{"folders/2"}},
		{Name: "accessPolicies/3", Title: "ci-active", Scopes: []string{"folders/3"}},
		{Name: "accessPolicies/4", Title: "ci-root", Scopes: []string{}},
	}
	included := []*regexp.Regexp{regexp.MustCompile("^ci-")}
	isResourceGone := func(scope string) bool {
		return scope != "folders/3"
	}

	var deleted []string
	deletePolicy := func(name string) (*accesscontextmanager.Operation, error) {
		deleted = append(deleted, name)
		return &accesscontextmanager.Operation{Name: "operations/" + name}, nil
	}

	processScopedAccessPolicies(policies, included, false, isResourceGone, deletePolicy)
	if expected := []string{"accessPolicies/1"}; !reflect.DeepEqual(deleted, expected) {
		t.Errorf("Expected deleted policies %v, got %v", expected, deleted)
	}

	deleted = nil
	processScopedAccessPolicies(policies, included, true, isResourceGone, deletePolicy)
	if len(deleted) != 0 {
		t.Errorf("Expected no deletions in dry-run mode, got %v", deleted)
	}
}
