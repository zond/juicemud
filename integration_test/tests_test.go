package integration_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	goccy "github.com/goccy/go-json"
	"github.com/zond/juicemud/storage"
)

var (
	testServer    *TestServer
	wizardClient  *terminalClient
	wizardUser    *storage.User
	sourceCounter atomic.Int64
)

// TestMain sets up the shared test server, wizard user, and connection for all integration tests.
func TestMain(m *testing.M) {
	ctx := context.Background()

	var err error
	testServer, err = NewTestServer()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create test server: %v\n", err)
		os.Exit(1)
	}
	defer testServer.Close()

	// Create and setup wizard user
	tc, err := createUser(testServer.SSHAddr(), "testuser", "testpass123")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create test user: %v\n", err)
		os.Exit(1)
	}
	tc.Close()

	wizardUser, err = testServer.Storage().LoadUser(ctx, "testuser")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load test user: %v\n", err)
		os.Exit(1)
	}
	wizardUser.Owner = true
	wizardUser.Wizard = true
	if err := testServer.Storage().StoreUser(ctx, wizardUser, true, ""); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to make testuser wizard: %v\n", err)
		os.Exit(1)
	}

	// Login as wizard and keep connection for tests
	wizardClient, err = loginUser(testServer.SSHAddr(), "testuser", "testpass123")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to login as wizard: %v\n", err)
		os.Exit(1)
	}
	defer wizardClient.Close()

	os.Exit(m.Run())
}

// uniqueSourcePath returns a unique source path for test isolation.
func uniqueSourcePath(base string) string {
	n := sourceCounter.Add(1)
	return fmt.Sprintf("/%s_%d.js", base, n)
}

// TestSetTimeout tests setTimeout() delayed events.
func TestSetTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Timer updates its description when started and when timeout fires
	timerSource := `setDescriptions([{Short: 'timer orb (idle)'}]);
addCallback('start', ['action'], (msg) => {
	setDescriptions([{Short: 'timer orb (started)'}]);
	setTimeout(200, 'timeout', {});
});
addCallback('timeout', ['emit'], (msg) => {
	setDescriptions([{Short: 'timer orb (fired)'}]);
});
`
	sourcePath := uniqueSourcePath("timer")
	if err := testServer.WriteSource(sourcePath, timerSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create timer: %v", err)
	}

	// Poll until timer is visible in room
	timerOutput, found := tc.waitForLookMatch("timer orb (idle)", defaultWaitTimeout)
	if !found {
		t.Fatalf("timer should be idle initially: %q", timerOutput)
	}

	// Start the timer
	if err := tc.sendLine("start timer orb"); err != nil {
		t.Fatalf("start timer orb command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("start timer orb command did not complete")
	}

	// Poll with look until we see the timer fired (setTimeout has 200ms delay)
	timerOutput, found = tc.waitForLookMatch("timer orb (fired)", defaultWaitTimeout)
	if !found {
		t.Fatalf("timer should show (fired) after timeout: %q", timerOutput)
	}
}

// TestStatsCommand tests the /stats wizard command for viewing JS statistics.
func TestStatsCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Table-driven tests for /stats subcommands
	tests := []struct {
		name     string
		cmd      string
		contains []string // All must be present
		either   []string // At least one must be present (if non-empty)
	}{
		{
			name:     "default shows summary",
			cmd:      "/stats",
			contains: []string{"Server Status", "EXECUTIONS", "ERRORS", "USERS", "STORAGE"},
		},
		{
			name:     "summary subcommand",
			cmd:      "/stats summary",
			contains: []string{"Server Status"},
		},
		{
			name:     "errors subcommand",
			cmd:      "/stats errors",
			contains: []string{"Error Summary"},
		},
		{
			name:   "errors locations",
			cmd:    "/stats errors locations",
			either: []string{"No error locations", "Location"},
		},
		{
			name:   "scripts subcommand",
			cmd:    "/stats scripts",
			either: []string{"No scripts", "Source Path"},
		},
		{
			name:   "objects subcommand",
			cmd:    "/stats objects",
			either: []string{"No objects", "Object ID"},
		},
		{
			name: "perf slow",
			cmd:  "/stats perf slow",
			// Output is either "No slow executions recorded." or "[HH:MM:SS] #objID path Xms"
			either: []string{"No slow executions", "ms"},
		},
		{
			name:     "flush subcommand",
			cmd:      "/stats flush",
			contains: []string{"Flush status:"},
			either:   []string{"OK", "FAILING"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, ok := tc.sendCommand(tt.cmd, defaultWaitTimeout)
			if !ok {
				t.Fatalf("%s did not complete: %q", tt.cmd, output)
			}

			// Check all required strings are present
			for _, s := range tt.contains {
				if !strings.Contains(output, s) {
					t.Errorf("%s should contain %q: %q", tt.cmd, s, output)
				}
			}

			// Check at least one of the either strings is present
			if len(tt.either) > 0 {
				found := false
				for _, s := range tt.either {
					if strings.Contains(output, s) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("%s should contain one of %v: %q", tt.cmd, tt.either, output)
				}
			}
		})
	}

	// Test /stats reset separately since it changes state
	t.Run("reset clears statistics", func(t *testing.T) {
		output, ok := tc.sendCommand("/stats reset", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/stats reset did not complete: %q", output)
		}
		if !strings.Contains(output, "Statistics reset") {
			t.Fatalf("/stats reset should confirm reset: %q", output)
		}

		// Verify reset worked
		output, ok = tc.sendCommand("/stats summary", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/stats summary after reset did not complete: %q", output)
		}
		if !strings.Contains(output, "Total: 0") {
			t.Fatalf("/stats summary after reset should show 'Total: 0': %q", output)
		}
	})

	// Test /stats help (unknown subcommand)
	t.Run("help shows usage", func(t *testing.T) {
		output, ok := tc.sendCommand("/stats help", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/stats help did not complete: %q", output)
		}
		if !strings.Contains(output, "usage:") {
			t.Fatalf("/stats help should show usage: %q", output)
		}
	})
}

// TestStatePersistence tests that object state persists across executions.
func TestStatePersistence(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create an object that uses state to count "tap" actions
	counterSource := `setDescriptions([{Short: 'tap counter', Long: 'A counter that tracks taps.'}]);

// Initialize counter if not set
if (state.count === undefined) {
	state.count = 0;
}

addCallback('tap', ['action'], (msg) => {
	state.count += 1;
	setDescriptions([{Short: 'tap counter (' + state.count + ' taps)', Long: 'A counter that has been tapped ' + state.count + ' times.'}]);
});
`
	sourcePath := uniqueSourcePath("counter")
	if err := testServer.WriteSource(sourcePath, counterSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	// Create the counter object
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create counter: %v", err)
	}

	// Tap the counter three times
	for i := 1; i <= 3; i++ {
		if err := tc.sendLine("tap"); err != nil {
			t.Fatalf("tap command %d: %v", i, err)
		}
		if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatalf("tap command %d did not complete", i)
		}

		// Wait for the description to update with the correct count
		expectedDesc := fmt.Sprintf("tap counter (%d taps)", i)
		output, found := tc.waitForLookMatch(expectedDesc, defaultWaitTimeout)
		if !found {
			t.Fatalf("state should persist count after tap %d, expected %q in output: %q", i, expectedDesc, output)
		}
	}
}

// TestCreatedEvent tests that the 'created' event is emitted with creator info.
func TestCreatedEvent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create an object that captures creator info on creation
	createdSource := `setDescriptions([{Short: 'witness stone (waiting)'}]);
addCallback('created', ['emit'], (msg) => {
	if (msg.CreatorID) {
		setDescriptions([{Short: 'witness stone (created by ' + msg.CreatorID + ')'}]);
	} else {
		setDescriptions([{Short: 'witness stone (no creator info)'}]);
	}
});
`
	sourcePath := uniqueSourcePath("witness")
	if err := testServer.WriteSource(sourcePath, createdSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	// The user's object ID is what we expect in the creator info
	userID := wizardUser.Object

	// Create the witness object
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create witness: %v", err)
	}

	// Wait for the witness to appear with the creator's ID in its description
	output, found := tc.waitForLookMatch("witness stone (created by "+userID+")", defaultWaitTimeout)
	if !found {
		t.Fatalf("witness should show creator ID in description: %q", output)
	}
}

// TestLookTarget tests the look command with a target object.
func TestLookTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create an object with both Short and Long descriptions
	tomeSource := `setDescriptions([{
	Short: 'dusty tome',
	Long: 'An ancient book bound in cracked leather. Strange symbols cover the spine, and the pages smell of forgotten ages.',
}]);
`
	sourcePath := uniqueSourcePath("tome")
	if err := testServer.WriteSource(sourcePath, tomeSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	// Create the tome object
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create tome: %v", err)
	}

	// Look at the tome using a single word from its Short description
	if err := tc.sendLine("look tome"); err != nil {
		t.Fatalf("look tome: %v", err)
	}
	output, ok := tc.waitForPrompt(2 * time.Second)
	if !ok {
		t.Fatalf("look dusty tome did not complete: %q", output)
	}

	// Verify the output shows the object name
	if !strings.Contains(output, "dusty tome") {
		t.Fatalf("look should show object name 'dusty tome': %q", output)
	}

	// Verify the output shows the Long description
	if !strings.Contains(output, "ancient book bound in cracked leather") {
		t.Fatalf("look should show Long description: %q", output)
	}
	if !strings.Contains(output, "forgotten ages") {
		t.Fatalf("look should show full Long description: %q", output)
	}
}

// TestRemoveCommand tests the /remove wizard command.
func TestRemoveCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	removableSource := `setDescriptions([{Short: 'removable widget'}]);
`
	sourcePath := uniqueSourcePath("removable")
	if err := testServer.WriteSource(sourcePath, removableSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	removableID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create removable: %v", err)
	}

	// Verify object exists via /inspect
	output, ok := tc.sendCommand(fmt.Sprintf("/inspect #%s", removableID), defaultWaitTimeout)
	if !ok || !strings.Contains(output, "removable widget") {
		t.Fatalf("removable object should exist before removal: %q", output)
	}

	// Remove the object
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", removableID)); err != nil {
		t.Fatalf("/remove command: %v", err)
	}
	if _, ok = tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove command did not complete")
	}

	// Verify object no longer exists via /inspect (should show error or empty)
	output, ok = tc.sendCommand(fmt.Sprintf("/inspect #%s", removableID), defaultWaitTimeout)
	if strings.Contains(output, "removable widget") {
		t.Fatalf("removable object should not exist after removal: %q", output)
	}

	// Test edge case: can't remove self - verify error message and we stay logged in
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", wizardUser.Object)); err != nil {
		t.Fatalf("/remove self command: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/remove self command did not complete: %q", output)
	}
	if !strings.Contains(output, "Can't remove yourself") {
		t.Fatalf("/remove self should show error 'Can't remove yourself': %q", output)
	}
	// Verify we're still logged in by checking we can look around
	if err := tc.sendLine("look"); err != nil {
		t.Fatalf("look after remove self: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("should still be logged in after failed self-removal: %q", output)
	}
}

// TestEmitInterObject tests emit() for inter-object communication.
func TestEmitInterObject(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Receiver updates its description when it receives a pong
	receiverSource := `setDescriptions([{Short: 'receiver orb (waiting)'}]);
addCallback('pong', ['emit'], (msg) => {
	setDescriptions([{Short: 'receiver orb (got: ' + msg.message + ')'}]);
});
`
	receiverPath := uniqueSourcePath("receiver")
	if err := testServer.WriteSource(receiverPath, receiverSource); err != nil {
		t.Fatalf("failed to create %s: %v", receiverPath, err)
	}

	// Sender takes target ID from msg.Line and emits to it
	senderSource := `setDescriptions([{Short: 'sender orb'}]);
addCallback('ping', ['action'], (msg) => {
	const targetId = msg.Line.replace(/^ping\s+/, '');
	emit(targetId, 'pong', {message: 'hello'});
	setDescriptions([{Short: 'sender orb (sent)'}]);
});
`
	senderPath := uniqueSourcePath("sender")
	if err := testServer.WriteSource(senderPath, senderSource); err != nil {
		t.Fatalf("failed to create %s: %v", senderPath, err)
	}

	receiverID, err := tc.createObject(receiverPath)
	if err != nil {
		t.Fatalf("create receiver: %v", err)
	}

	if _, err := tc.createObject(senderPath); err != nil {
		t.Fatalf("create sender: %v", err)
	}

	// Ping the sender with the receiver's ID as target
	if err := tc.sendLine(fmt.Sprintf("ping %s", receiverID)); err != nil {
		t.Fatalf("ping command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("ping receiver command did not complete")
	}

	// Poll with look until we see the receiver got the message (emit has ~100ms delay)
	lookOutput, found := tc.waitForLookMatch("receiver orb (got: hello)", defaultWaitTimeout)
	if !found {
		t.Fatalf("receiver did not update description after receiving emit: %q", lookOutput)
	}
	if !strings.Contains(lookOutput, "sender orb (sent)") {
		t.Fatalf("sender did not update description after emit: %q", lookOutput)
	}
}

// TestCircularContainerPrevention tests that circular container relationships are prevented.
func TestCircularContainerPrevention(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create two container objects with distinct names
	containerASource := `// Container A
setDescriptions([{
	Short: 'outer box',
	Long: 'The outer container.',
}]);
`
	containerBSource := `// Container B
setDescriptions([{
	Short: 'inner box',
	Long: 'The inner container.',
}]);
`
	containerAPath := uniqueSourcePath("containerA")
	containerBPath := uniqueSourcePath("containerB")
	if err := testServer.WriteSource(containerAPath, containerASource); err != nil {
		t.Fatalf("failed to create %s: %v", containerAPath, err)
	}
	if err := testServer.WriteSource(containerBPath, containerBSource); err != nil {
		t.Fatalf("failed to create %s: %v", containerBPath, err)
	}

	// Create container A (outer box)
	containerAID, err := tc.createObject(containerAPath)
	if err != nil {
		t.Fatalf("create container A: %v", err)
	}

	// Create container B (inner box)
	containerBID, err := tc.createObject(containerBPath)
	if err != nil {
		t.Fatalf("create container B: %v", err)
	}

	// Get container A's original location before moving B into it
	containerAOriginalLoc := tc.getLocation(fmt.Sprintf("#%s", containerAID))
	if containerAOriginalLoc == "" {
		t.Fatal("could not determine container A's location")
	}

	// Move B into A (should succeed)
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", containerBID, containerAID)); err != nil {
		t.Fatalf("/move B into A: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/move B into A did not complete: %q", output)
	}
	// Verify B is now inside A
	if !tc.waitForLocation(fmt.Sprintf("#%s", containerBID), containerAID, defaultWaitTimeout) {
		t.Fatal("container B did not move into A")
	}

	// Try to move A into B (should fail - circular)
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", containerAID, containerBID)); err != nil {
		t.Fatalf("/move A into B: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/move A into B did not complete: %q", output)
	}
	// Should contain error about circular containment
	if !strings.Contains(output, "cannot move object into itself") {
		t.Fatalf("circular move should fail with error, got: %q", output)
	}

	// Verify A is still in its original location
	if !tc.waitForLocation(fmt.Sprintf("#%s", containerAID), containerAOriginalLoc, defaultWaitTimeout) {
		t.Fatalf("container A should still be in %s after failed circular move", containerAOriginalLoc)
	}

	// Test self-move: try to move A into A (should fail)
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", containerAID, containerAID)); err != nil {
		t.Fatalf("/move A into A: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/move A into A did not complete: %q", output)
	}
	if !strings.Contains(output, "cannot move object into itself") {
		t.Fatalf("self-move should fail with error, got: %q", output)
	}

	// Test deeper nesting: A contains B, B contains C, try to move A into C
	containerCSource := `// Container C
setDescriptions([{
	Short: 'deep box',
	Long: 'The deepest container.',
}]);
`
	containerCPath := uniqueSourcePath("containerC")
	if err := testServer.WriteSource(containerCPath, containerCSource); err != nil {
		t.Fatalf("failed to create %s: %v", containerCPath, err)
	}
	containerCID, err := tc.createObject(containerCPath)
	if err != nil {
		t.Fatalf("create container C: %v", err)
	}

	// Move C into B (so now A > B > C)
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", containerCID, containerBID)); err != nil {
		t.Fatalf("/move C into B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move C into B did not complete")
	}
	if !tc.waitForLocation(fmt.Sprintf("#%s", containerCID), containerBID, defaultWaitTimeout) {
		t.Fatal("container C did not move into B")
	}

	// Try to move A into C (should fail - C is inside B which is inside A)
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", containerAID, containerCID)); err != nil {
		t.Fatalf("/move A into C: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/move A into C did not complete: %q", output)
	}
	if !strings.Contains(output, "cannot move object into itself") {
		t.Fatalf("deep circular move should fail with error, got: %q", output)
	}
}

// TestExitAtUniverseRoot tests that /exit at genesis fails gracefully.
func TestExitAtUniverseRoot(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// First, ensure we're in genesis (which has no parent location)
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Verify we're in genesis
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("should be in genesis for exit test")
	}

	// Drain any stale notifications before the command
	tc.readUntil(50*time.Millisecond, nil)

	// Try to /exit from genesis - should fail with friendly message
	if err := tc.sendLine("/exit"); err != nil {
		t.Fatalf("/exit at genesis: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/exit at genesis did not complete: %q", output)
	}
	if !strings.Contains(output, "Unable to leave the universe") {
		t.Fatalf("/exit at genesis should fail: %q", output)
	}

	// Verify we're still in genesis (didn't move)
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("should still be in genesis after failed /exit")
	}
}

// TestRemoveCurrentLocation tests that /remove current location fails gracefully.
func TestRemoveCurrentLocation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Ensure we're in genesis first
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a room to test with
	removeTestRoomSource := `setDescriptions([{Short: 'remove test room', Long: 'A room for testing /remove edge case.'}]);
setExits([{Name: 'out', Destination: 'genesis'}]);
`
	sourcePath := uniqueSourcePath("remove_test_room")
	if err := testServer.WriteSource(sourcePath, removeTestRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	removeTestRoomID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create remove_test_room: %v", err)
	}

	// Enter the test room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", removeTestRoomID)); err != nil {
		t.Fatalf("/enter remove_test_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter remove_test_room did not complete")
	}

	// Verify we're in the test room
	if !tc.waitForLocation("", removeTestRoomID, defaultWaitTimeout) {
		t.Fatal("should be in remove_test_room")
	}

	// Drain any stale notifications before the command
	tc.readUntil(50*time.Millisecond, nil)

	// Try to /remove our current location - should fail
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", removeTestRoomID)); err != nil {
		t.Fatalf("/remove current location: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/remove current location did not complete: %q", output)
	}
	if !strings.Contains(output, "Can't remove current location") {
		t.Fatalf("/remove current location should fail with 'Can't remove current location': %q", output)
	}

	// Verify the room still exists (wasn't removed)
	_, err = tc.inspect(fmt.Sprintf("#%s", removeTestRoomID))
	if err != nil {
		t.Fatalf("room should still exist after failed /remove: %v", err)
	}

	// Return to genesis
	if err := tc.sendLine("out"); err != nil {
		t.Fatalf("out from remove_test_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("out from remove_test_room did not complete")
	}
}

// TestJavaScriptImports tests the @import directive for JavaScript modules.
func TestJavaScriptImports(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a library file that exports a utility function
	libPath := uniqueSourcePath("lib/greeter")
	libSource := `// Library that provides greeting functionality
var greeter = greeter || {};
greeter.hello = function(name) {
    return 'Hello, ' + name + '!';
};
`
	if err := ts.WriteSource(libPath, libSource); err != nil {
		t.Fatalf("failed to create %s: %v", libPath, err)
	}

	// Create an object that imports the library
	importerPath := uniqueSourcePath("importer")
	importerSource := fmt.Sprintf(`// @import %s

addCallback('greet', ['action'], function(msg) {
    // Use the imported greeter library
    var greeting = greeter.hello('World');
    setDescriptions([{Short: 'greeter (' + greeting + ')'}]);
    log('Greeting result: ' + greeting);
    return true;
});

setDescriptions([{Short: 'greeter (idle)'}]);
`, libPath)
	if err := ts.WriteSource(importerPath, importerSource); err != nil {
		t.Fatalf("failed to create %s: %v", importerPath, err)
	}

	// Create an object using the importer source
	importerID, err := tc.createObject(importerPath)
	if err != nil {
		t.Fatalf("create importer object: %v", err)
	}

	// Verify the object was created with initial description
	output, ok := tc.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatal("look for importer did not complete")
	}
	if !strings.Contains(output, "greeter (idle)") {
		t.Fatalf("importer should show initial 'greeter (idle)' description: %q", output)
	}

	// Invoke the greet command which uses the imported library
	output, ok = tc.sendCommand("greet", defaultWaitTimeout)
	if !ok {
		t.Fatal("greet command did not complete")
	}

	// Verify the command worked by checking the updated description
	greetLookOutput, ok := tc.waitForLookMatch("greeter (Hello, World!)", defaultWaitTimeout)
	if !ok {
		t.Fatalf("greet command should update description to show greeting, got: %q", greetLookOutput)
	}

	// Test relative imports - create a chain of imports
	mobsBasePath := uniqueSourcePath("mobs/base")
	baseSource := `// Base functionality for mobs
var mobBase = mobBase || {};
mobBase.species = 'unknown';
mobBase.describe = function() {
    return 'A ' + this.species + ' creature';
};
`
	if err := ts.WriteSource(mobsBasePath, baseSource); err != nil {
		t.Fatalf("failed to create %s: %v", mobsBasePath, err)
	}

	// Dog uses relative import to base - need to compute relative path
	// Since both are in unique paths, we'll use absolute path for simplicity
	dogPath := uniqueSourcePath("mobs/dog")
	dogSource := fmt.Sprintf(`// @import %s

// Override species
mobBase.species = 'canine';

addCallback('bark', ['action'], (msg) => {
    setDescriptions([{Short: 'dog (' + mobBase.describe() + ')'}]);
    return true;
});

setDescriptions([{Short: 'dog (sleeping)'}]);
`, mobsBasePath)
	if err := ts.WriteSource(dogPath, dogSource); err != nil {
		t.Fatalf("failed to create %s: %v", dogPath, err)
	}

	// Create a dog object
	dogID, err := tc.createObject(dogPath)
	if err != nil {
		t.Fatalf("create dog object: %v", err)
	}

	// Verify initial state
	output, ok = tc.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatal("look for dog did not complete")
	}
	if !strings.Contains(output, "dog (sleeping)") {
		t.Fatalf("dog should show initial 'dog (sleeping)' description: %q", output)
	}

	// Invoke bark command which uses the imported base
	output, ok = tc.sendCommand("bark", defaultWaitTimeout)
	if !ok {
		t.Fatal("bark command did not complete")
	}

	// Verify the command worked with the imported base functionality
	_, ok = tc.waitForLookMatch("dog (A canine creature)", defaultWaitTimeout)
	if !ok {
		t.Fatal("bark command should update description using imported base")
	}

	// Clean up test objects
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", importerID)); err != nil {
		t.Fatalf("/remove importer: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove importer did not complete")
	}

	if err := tc.sendLine(fmt.Sprintf("/remove #%s", dogID)); err != nil {
		t.Fatalf("/remove dog: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove dog did not complete")
	}
}

// TestExitFailedEvent tests the exitFailed event when exit challenges fail.
func TestExitFailedEvent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis for exitFailed: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis for exitFailed did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("should be in genesis for exitFailed test")
	}

	// Create a room that:
	// 1. Has an exit with UseChallenges and a Message
	// 2. Registers callback for 'exitFailed' to update description
	exitFailedRoomPath := uniqueSourcePath("exitfailed_room")
	exitFailedRoomSource := `// Room for testing exitFailed event
setDescriptions([{
	Short: 'Exit Failed Test Room (idle)',
	Unique: true,
	Long: 'A room for testing the exitFailed event.',
}]);
setExits([
	{
		Descriptions: [{Short: 'out'}],
		Destination: 'genesis',
	},
	{
		Descriptions: [{Short: 'blocked'}],
		Destination: 'genesis',
		UseChallenge: {Skills: {telekinesis: true}, Level: 100, Message: 'The door remains firmly shut.'},
	},
]);
addCallback('exitFailed', ['emit'], (msg) => {
	// Update room description to confirm we received the event
	var exitName = msg.Exit && msg.Exit.Descriptions && msg.Exit.Descriptions[0] ? msg.Exit.Descriptions[0].Short : 'unknown';
	var subjectId = msg.Subject && msg.Subject.ID ? msg.Subject.ID : 'unknown';
	setDescriptions([{
		Short: 'Exit Failed Test Room (saw: ' + exitName + ', by: ' + subjectId.substring(0, 8) + ')',
		Unique: true,
		Long: 'A room for testing the exitFailed event.',
	}]);
});
`
	if err := ts.WriteSource(exitFailedRoomPath, exitFailedRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", exitFailedRoomPath, err)
	}

	// Create the room
	exitFailedRoomID, err := tc.createObject(exitFailedRoomPath)
	if err != nil {
		t.Fatalf("create exitfailed_room: %v", err)
	}

	// Enter the room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", exitFailedRoomID)); err != nil {
		t.Fatalf("/enter exitfailed_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter exitfailed_room did not complete")
	}
	if !tc.waitForLocation("", exitFailedRoomID, defaultWaitTimeout) {
		t.Fatal("user did not move to exitfailed_room")
	}

	// Verify initial room description
	output, ok := tc.waitForLookMatch("Exit Failed Test Room (idle)", defaultWaitTimeout)
	if !ok {
		t.Fatalf("look did not show initial exitfailed room description: %q", output)
	}

	// Try to use the blocked exit (should fail - no telekinesis skill)
	output, ok = tc.sendCommand("blocked", defaultWaitTimeout)
	if !ok {
		t.Fatal("blocked exit command did not complete")
	}

	// Verify the challenge message was printed
	if !strings.Contains(output, "The door remains firmly shut.") {
		t.Fatalf("blocked exit should print challenge message: %q", output)
	}

	// Verify user is still in the room
	selfInspect, err := tc.inspect("")
	if err != nil {
		t.Fatalf("failed to inspect self after exitFailed: %v", err)
	}
	if selfInspect.GetLocation() != exitFailedRoomID {
		t.Fatalf("user should still be in exitfailed_room after failed exit, but is in %q", selfInspect.GetLocation())
	}

	// Wait for the room's description to change (confirms exitFailed event was received)
	output, ok = tc.waitForLookMatch("Exit Failed Test Room (saw: blocked", defaultWaitTimeout)
	if !ok {
		t.Fatalf("room should have received exitFailed event and updated description: %q", output)
	}

	// Cleanup: exit back to genesis
	if err := tc.sendLine("out"); err != nil {
		t.Fatalf("out exit command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("out exit command did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("user did not move to genesis via 'out' exit")
	}

	// Remove the test room
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", exitFailedRoomID)); err != nil {
		t.Fatalf("/remove exitfailed_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove exitfailed_room did not complete")
	}
}

// TestRenderExitFailed tests the renderExitFailed callback for custom failure messages.
func TestRenderExitFailed(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis for renderExitFailed: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis for renderExitFailed did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("should be in genesis for renderExitFailed test")
	}

	// Create a room with:
	// 1. An exit with a high-level skill challenge
	// 2. A renderExitFailed callback that returns a custom message with the blamed skill
	renderExitFailedRoomPath := uniqueSourcePath("render_exit_failed_room")
	renderExitFailedRoomSource := `// Room for testing renderExitFailed callback
setDescriptions([{
	Short: 'Render Exit Failed Test Room',
	Unique: true,
	Long: 'A room for testing the renderExitFailed callback.',
}]);
setExits([
	{
		Descriptions: [{Short: 'out'}],
		Destination: 'genesis',
	},
	{
		Descriptions: [{Short: 'magic'}],
		Destination: 'genesis',
		UseChallenge: {Skills: {sorcery: true, enchantment: true}, Level: 100},
	},
]);
addCallback('renderExitFailed', ['emit'], (msg) => {
	// Return custom message using blamedSkill
	var blamedSkill = msg.BlamedSkill || 'unknown skill';
	return {Message: 'Your weak ' + blamedSkill + ' prevents you from passing!'};
});
`
	if err := ts.WriteSource(renderExitFailedRoomPath, renderExitFailedRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", renderExitFailedRoomPath, err)
	}

	// Create the room
	renderExitFailedRoomID, err := tc.createObject(renderExitFailedRoomPath)
	if err != nil {
		t.Fatalf("create render_exit_failed_room: %v", err)
	}

	// Enter the room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", renderExitFailedRoomID)); err != nil {
		t.Fatalf("/enter render_exit_failed_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter render_exit_failed_room did not complete")
	}
	if !tc.waitForLocation("", renderExitFailedRoomID, defaultWaitTimeout) {
		t.Fatal("user did not move to render_exit_failed_room")
	}

	// Try to use the magic exit (should fail - no sorcery/enchantment skills)
	if err := tc.sendLine("magic"); err != nil {
		t.Fatalf("magic exit command: %v", err)
	}
	// Wait for the custom failure message from renderExitFailed callback
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("magic exit command did not complete")
	}
	// Should contain our custom message with blamedSkill
	if !strings.Contains(output, "Your weak") || !strings.Contains(output, "prevents you from passing") {
		t.Fatalf("expected custom renderExitFailed message, got: %q", output)
	}
	// Should mention either sorcery or enchantment (the blamed skill)
	if !strings.Contains(output, "sorcery") && !strings.Contains(output, "enchantment") {
		t.Fatalf("expected blamedSkill (sorcery or enchantment) in message, got: %q", output)
	}

	// Verify user is still in the room
	selfInspect, err := tc.inspect("")
	if err != nil {
		t.Fatalf("failed to inspect self after renderExitFailed: %v", err)
	}
	if selfInspect.GetLocation() != renderExitFailedRoomID {
		t.Fatalf("user should still be in render_exit_failed_room after failed exit, but is in %q", selfInspect.GetLocation())
	}

	// Cleanup: exit back to genesis
	if err := tc.sendLine("out"); err != nil {
		t.Fatalf("out exit command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("out exit command did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("user did not return to genesis after cleanup")
	}

	// Remove the test room
	if err := tc.sendLine(fmt.Sprintf("/remove #%s", renderExitFailedRoomID)); err != nil {
		t.Fatalf("/remove render_exit_failed_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove render_exit_failed_room did not complete")
	}
}

// TestSetInterval tests setInterval() and clearInterval() for periodic events.
func TestSetInterval(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis for interval: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis for interval did not complete")
	}

	// Create an object that uses setInterval to count ticks
	// Minimum interval is 5000ms (5 seconds)
	sourcePath := uniqueSourcePath("pulsing_gem")
	intervalSource := `
// Only initialize on first run (state.tickCount will be undefined)
if (state.tickCount === undefined) {
	state.tickCount = 0;
	state.intervalId = setInterval(5000, 'tick', {});
	setDescriptions([{Short: 'pulsing gem (0 pulses)'}]);
}

addCallback('tick', ['emit'], (msg) => {
	state.tickCount = (state.tickCount || 0) + 1;
	setDescriptions([{Short: 'pulsing gem (' + state.tickCount + ' pulses)'}]);
});

addCallback('halt', ['action'], (msg) => {
	if (state.intervalId) {
		clearInterval(state.intervalId);
		state.intervalId = null;
		setDescriptions([{Short: 'dormant gem (halted at ' + state.tickCount + ')'}]);
	}
});
`
	if err := ts.WriteSource(sourcePath, intervalSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	pulsingGemID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create pulsing_gem: %v", err)
	}

	// Verify object starts with 0 pulses
	output, found := tc.waitForLookMatch("pulsing gem (0 pulses)", defaultWaitTimeout)
	if !found {
		t.Fatalf("pulsing gem should start with 0 pulses: %q", output)
	}

	// Wait for the first tick (interval is 5000ms, need ~6s to see 1 pulse)
	intervalWaitTimeout := 12 * time.Second
	output, found = tc.waitForLookMatch("1 pulses", intervalWaitTimeout)
	if !found {
		t.Fatalf("interval should have fired at least once: %q", output)
	}

	// Halt the interval
	if err := tc.sendLine("halt"); err != nil {
		t.Fatalf("halt command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("halt command did not complete")
	}

	// Verify it shows dormant/halted
	output, found = tc.waitForLookMatch("dormant gem (halted at", defaultWaitTimeout)
	if !found {
		t.Fatalf("gem should show halted: %q", output)
	}

	// Record the pulse count when halted
	var haltedPulses int
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(line, "halted at") {
			parts := strings.Split(line, "halted at ")
			if len(parts) > 1 {
				numStr := strings.TrimSuffix(strings.TrimSpace(parts[1]), ")")
				fmt.Sscanf(numStr, "%d", &haltedPulses)
			}
		}
	}

	// Wait longer than the interval period to verify no more pulses occurred.
	// NOTE: A fixed sleep is unavoidable here because we're testing that an event
	// does NOT fire - there's nothing to poll for or wait on.
	time.Sleep(6 * time.Second)
	output, ok := tc.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatal("look after halt did not complete")
	}
	// The description should still show the same halted pulse count
	if !strings.Contains(output, fmt.Sprintf("halted at %d", haltedPulses)) {
		t.Fatalf("interval should not fire after clearInterval: %q (expected halted at %d)", output, haltedPulses)
	}

	// Cleanup with verification
	tc.removeObject(t, pulsingGemID, true)
}

// TestIntervalsCommand tests the /intervals wizard command for listing intervals.
func TestIntervalsCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a new interval object (minimum interval is 5000ms)
	sourcePath := uniqueSourcePath("interval_lister")
	intervalListSource := `
setDescriptions([{Short: 'interval lister'}]);
if (state.intervalId === undefined) {
	state.intervalId = setInterval(5000, 'heartbeat', {type: 'beat'});
}
`
	if err := ts.WriteSource(sourcePath, intervalListSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	intervalListerID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create interval_lister: %v", err)
	}

	// Check /intervals command shows the interval
	output, ok := tc.sendCommand("/intervals", defaultWaitTimeout)
	if !ok {
		t.Fatal("/intervals command did not complete")
	}
	if !strings.Contains(output, intervalListerID) {
		t.Fatalf("/intervals should show object ID: %q", output)
	}
	if !strings.Contains(output, "heartbeat") {
		t.Fatalf("/intervals should show event name 'heartbeat': %q", output)
	}
	if !strings.Contains(output, "5000") {
		t.Fatalf("/intervals should show interval ms: %q", output)
	}

	// Check /intervals #objectid shows intervals for that specific object
	output, ok = tc.sendCommand(fmt.Sprintf("/intervals #%s", intervalListerID), defaultWaitTimeout)
	if !ok {
		t.Fatal("/intervals #objectid command did not complete")
	}
	if !strings.Contains(output, "heartbeat") {
		t.Fatalf("/intervals #objectid should show event name 'heartbeat': %q", output)
	}
	if !strings.Contains(output, "5000") {
		t.Fatalf("/intervals #objectid should show interval ms: %q", output)
	}
	if strings.Contains(output, "No intervals") {
		t.Fatalf("/intervals #objectid should NOT say 'No intervals': %q", output)
	}

	// Cleanup with verification
	tc.removeObject(t, intervalListerID, true)
}

// TestOrphanedIntervalCleanup tests that intervals are removed when their object is deleted.
func TestOrphanedIntervalCleanup(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create an object with a short interval (minimum 5000ms)
	sourcePath := uniqueSourcePath("orphan_interval")
	orphanSource := `
setDescriptions([{Short: 'orphan interval test'}]);
if (state.intervalId === undefined) {
	state.intervalId = setInterval(5000, 'tick', {});
}
`
	if err := ts.WriteSource(sourcePath, orphanSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	objectID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create object: %v", err)
	}

	// Verify interval exists
	output, ok := tc.sendCommand("/intervals", defaultWaitTimeout)
	if !ok {
		t.Fatal("/intervals command did not complete")
	}
	if !strings.Contains(output, objectID) {
		t.Fatalf("/intervals should show object ID %s: %q", objectID, output)
	}

	// Remove the object (this should NOT immediately remove the interval,
	// but the interval should be cleaned up when it next fires)
	tc.removeObject(t, objectID, true)

	// Wait for the interval to fire (5 seconds + buffer)
	time.Sleep(6 * time.Second)

	// Verify interval was cleaned up
	output, ok = tc.sendCommand("/intervals", defaultWaitTimeout)
	if !ok {
		t.Fatal("/intervals command did not complete after cleanup")
	}
	if strings.Contains(output, objectID) {
		t.Fatalf("interval should have been cleaned up after object removal, but found objectID %s: %q", objectID, output)
	}
}

// TestCreateRemoveObject tests createObject() and removeObject() JS APIs.
func TestCreateRemoveObject(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer
	ctx := context.Background()

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a coin source that records its creator
	coinPath := uniqueSourcePath("test_coin")
	coinSource := `
setDescriptions([{Short: 'gold coin'}]);

addCallback('created', ['emit'], (msg) => {
	state.creatorId = msg.CreatorID;
});
`
	if err := ts.WriteSource(coinPath, coinSource); err != nil {
		t.Fatalf("failed to create %s: %v", coinPath, err)
	}

	// Create a spawner that can create and remove coins
	spawnerPath := uniqueSourcePath("coin_spawner")
	spawnerSource := fmt.Sprintf(`
setDescriptions([{Short: 'coin spawner'}]);

addCallback('spawn', ['action'], (msg) => {
	var coinId = createObject('%s', getLocation());
	state.lastSpawned = coinId;
	state.spawnCount = (state.spawnCount || 0) + 1;
});

addCallback('cleanup', ['action'], (msg) => {
	if (state.lastSpawned) {
		removeObject(state.lastSpawned);
		state.lastSpawned = null;
	}
});
`, coinPath)
	if err := ts.WriteSource(spawnerPath, spawnerSource); err != nil {
		t.Fatalf("failed to create %s: %v", spawnerPath, err)
	}

	// Create the spawner object (created in the current room as a sibling)
	spawnerID, err := tc.createObject(spawnerPath)
	if err != nil {
		t.Fatalf("create coin_spawner: %v", err)
	}

	// Type "spawn" command - routed to sibling's action callback
	if err := tc.sendLine("spawn"); err != nil {
		t.Fatalf("spawn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("spawn command did not complete")
	}

	// Wait for the coin to be created and verify it exists
	var coinID string
	if !waitForCondition(defaultWaitTimeout, 50*time.Millisecond, func() bool {
		spawner, err := ts.Storage().AccessObject(ctx, spawnerID, nil)
		if err != nil {
			return false
		}
		var spawnerState map[string]any
		if err := goccy.Unmarshal([]byte(spawner.GetState()), &spawnerState); err != nil {
			return false
		}
		if id, ok := spawnerState["lastSpawned"].(string); ok && id != "" {
			coinID = id
			return true
		}
		return false
	}) {
		t.Fatal("coin not spawned within timeout")
	}

	// Verify the coin exists and has the creator set
	coin, err := ts.Storage().AccessObject(ctx, coinID, nil)
	if err != nil {
		t.Fatalf("coin object not found: %v", err)
	}
	if coin.GetSourcePath() != coinPath {
		t.Fatalf("coin has wrong source path: %q", coin.GetSourcePath())
	}

	// Look should show the coin
	output, ok := tc.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatal("look command did not complete")
	}
	if !strings.Contains(output, "gold coin") {
		t.Fatalf("look should show spawned coin: %q", output)
	}

	// Type "cleanup" command - routed to sibling's action callback
	if err := tc.sendLine("cleanup"); err != nil {
		t.Fatalf("cleanup command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("cleanup command did not complete")
	}

	// Wait for the coin to be removed
	if !waitForCondition(defaultWaitTimeout, 50*time.Millisecond, func() bool {
		_, err := ts.Storage().AccessObject(ctx, coinID, nil)
		return err != nil // Object should not exist
	}) {
		t.Fatal("coin not removed within timeout")
	}

	// Look should no longer show the coin
	output, ok = tc.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatal("look command did not complete")
	}
	if strings.Contains(output, "gold coin") {
		t.Fatalf("look should not show removed coin: %q", output)
	}

	// Test self-removal: create an object that removes itself
	selfRemovePath := uniqueSourcePath("self_remover")
	selfRemoveSource := `
setDescriptions([{Short: 'ephemeral object'}]);

addCallback('vanish', ['action'], (msg) => {
	removeObject(getId());
});
`
	if err := ts.WriteSource(selfRemovePath, selfRemoveSource); err != nil {
		t.Fatalf("failed to create %s: %v", selfRemovePath, err)
	}

	ephemeralID, err := tc.createObject(selfRemovePath)
	if err != nil {
		t.Fatalf("create self_remover: %v", err)
	}

	// Verify it exists
	if _, err := ts.Storage().AccessObject(ctx, ephemeralID, nil); err != nil {
		t.Fatalf("ephemeral object not found: %v", err)
	}

	// Type "vanish" command - routed to sibling's action callback, object removes itself
	if err := tc.sendLine("vanish"); err != nil {
		t.Fatalf("vanish command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("vanish command did not complete")
	}

	// Wait for self-removal
	if !waitForCondition(defaultWaitTimeout, 50*time.Millisecond, func() bool {
		_, err := ts.Storage().AccessObject(ctx, ephemeralID, nil)
		return err != nil // Object should not exist
	}) {
		t.Fatal("self-removal failed within timeout")
	}

	// Cleanup spawner with verification
	tc.removeObject(t, spawnerID, true)
}

// TestRemoveCallback tests the removeCallback() JS API.
func TestRemoveCallback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions with other tests
	if _, err := tc.enterIsolatedRoom(ts, "removeCallback"); err != nil {
		t.Fatalf("failed to enter isolated room for removeCallback test: %v", err)
	}

	// Create an object that has a callback, then removes it
	sourcePath := uniqueSourcePath("callback_test")
	removeCallbackSource := `setDescriptions([{Short: 'callback test object (has callback) proof:0'}]);
addCallback('ping', ['action'], (msg) => {
	// This callback will be removed by 'disable'
	setDescriptions([{Short: 'callback test object (ping received) proof:' + (state.proofCount || 0)}]);
});
addCallback('pingproof', ['action'], (msg) => {
	// This callback is never removed, proves the action was dispatched
	state.proofCount = (state.proofCount || 0) + 1;
});
addCallback('disable', ['action'], (msg) => {
	removeCallback('ping');
	setDescriptions([{Short: 'callback test object (ping disabled) proof:' + (state.proofCount || 0)}]);
});
addCallback('checkproof', ['action'], (msg) => {
	// Used to verify proof count without triggering ping
	setDescriptions([{Short: 'callback test object (checked) proof:' + (state.proofCount || 0)}]);
});
`
	if err := ts.WriteSource(sourcePath, removeCallbackSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create callback_test: %v", err)
	}

	// First verify ping callback works - also triggers pingproof (proof:0->1)
	if err := tc.sendLine("ping"); err != nil {
		t.Fatalf("ping command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("ping command did not complete")
	}
	// Also trigger pingproof to update proof count
	if err := tc.sendLine("pingproof"); err != nil {
		t.Fatalf("pingproof command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("pingproof command did not complete")
	}
	// Check proof via checkproof action (should be 1 after pingproof)
	if err := tc.sendLine("checkproof"); err != nil {
		t.Fatalf("checkproof command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("checkproof command did not complete")
	}
	_, found := tc.waitForObject("*callback test*checked*proof:1*", defaultWaitTimeout)
	if !found {
		t.Fatal("callback test object should show proof:1 after pingproof")
	}

	// Now disable the callback (removes 'ping' but not 'pingproof')
	if err := tc.sendLine("disable"); err != nil {
		t.Fatalf("disable command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("disable command did not complete")
	}
	_, found = tc.waitForObject("*callback test*ping disabled*proof:1*", defaultWaitTimeout)
	if !found {
		t.Fatal("callback test object did not confirm ping disabled with proof:1")
	}

	// Ping again - should NOT change description since callback was removed
	if err := tc.sendLine("ping"); err != nil {
		t.Fatalf("second ping command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("second ping command did not complete")
	}
	// pingproof again to prove action was dispatched (proof:1->2)
	if err := tc.sendLine("pingproof"); err != nil {
		t.Fatalf("second pingproof command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("second pingproof command did not complete")
	}
	// Verify via checkproof: proof should be 2 AND description should still be "ping disabled"
	if err := tc.sendLine("checkproof"); err != nil {
		t.Fatalf("final checkproof command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("final checkproof command did not complete")
	}
	// proof:2 proves pingproof was called (action dispatched), but description shows "checked" not "ping received"
	// which proves the 'ping' callback was removed
	_, found = tc.waitForObject("*callback test*checked*proof:2*", defaultWaitTimeout)
	if !found {
		t.Fatal("callback test object should show 'checked' with proof:2, proving ping action was dispatched but callback removed")
	}
}

// TestGetSetSourcePath tests getSourcePath() and setSourcePath() JS APIs.
func TestGetSetSourcePath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions with other tests
	if _, err := tc.enterIsolatedRoom(ts, "sourcePath"); err != nil {
		t.Fatalf("failed to enter isolated room for sourcePath test: %v", err)
	}

	// Create an object that can report and change its source path
	sourcePath := uniqueSourcePath("source_path_test")
	newSourcePath := uniqueSourcePath("new_source")
	sourcePathSource := fmt.Sprintf(`setDescriptions([{Short: 'source path tester (ready)'}]);
addCallback('getpath', ['action'], (msg) => {
	const path = getSourcePath();
	setDescriptions([{Short: 'source path tester (path:' + path + ')'}]);
});
addCallback('setpath', ['action'], (msg) => {
	setSourcePath('%s');
	// Note: description will be reset on next reload, so we verify via /inspect
});
`, newSourcePath)
	if err := ts.WriteSource(sourcePath, sourcePathSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	// Create the new source file so the object can still run after path change
	if err := ts.WriteSource(newSourcePath, sourcePathSource); err != nil {
		t.Fatalf("failed to create %s: %v", newSourcePath, err)
	}
	sourcePathObjID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create source_path_test: %v", err)
	}

	// Test getSourcePath() - verify it returns the correct path via description
	if err := tc.sendLine("getpath"); err != nil {
		t.Fatalf("getpath command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("getpath command did not complete")
	}
	_, found := tc.waitForObject("*source path tester*path:"+sourcePath+"*", defaultWaitTimeout)
	if !found {
		t.Fatalf("getSourcePath() should return %s initially", sourcePath)
	}

	// Also verify via /inspect
	if !tc.waitForSourcePath(fmt.Sprintf("#%s", sourcePathObjID), sourcePath, defaultWaitTimeout) {
		t.Fatalf("source path should be %s initially via /inspect", sourcePath)
	}

	// Test setSourcePath - change the path
	if err := tc.sendLine("setpath"); err != nil {
		t.Fatalf("setpath command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("setpath command did not complete")
	}

	// Verify SourcePath changed via /inspect (description gets reset on reload)
	if !tc.waitForSourcePath(fmt.Sprintf("#%s", sourcePathObjID), newSourcePath, defaultWaitTimeout) {
		t.Fatalf("source path should be %s after setSourcePath", newSourcePath)
	}
}

// TestGetSetLearning tests getLearning() and setLearning() JS APIs.
func TestGetSetLearning(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "learning"); err != nil {
		t.Fatalf("failed to enter isolated room for learning test: %v", err)
	}

	// Create an object that can toggle learning mode
	sourcePath := uniqueSourcePath("learning_test")
	learningSource := `setDescriptions([{Short: 'learning tester (ready)'}]);
addCallback('checklearn', ['action'], (msg) => {
	const learning = getLearning();
	setDescriptions([{Short: 'learning tester (learning:' + learning + ')'}]);
});
addCallback('enablelearn', ['action'], (msg) => {
	setLearning(true);
	setDescriptions([{Short: 'learning tester (enabled)'}]);
});
addCallback('disablelearn', ['action'], (msg) => {
	setLearning(false);
	setDescriptions([{Short: 'learning tester (disabled)'}]);
});
`
	if err := ts.WriteSource(sourcePath, learningSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create learning_test: %v", err)
	}

	// Check initial learning state (should be false)
	if err := tc.sendLine("checklearn"); err != nil {
		t.Fatalf("checklearn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("checklearn command did not complete")
	}
	_, found := tc.waitForObject("*learning tester*learning:false*", defaultWaitTimeout)
	if !found {
		t.Fatal("learning should be false initially")
	}

	// Enable learning
	if err := tc.sendLine("enablelearn"); err != nil {
		t.Fatalf("enablelearn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("enablelearn command did not complete")
	}
	_, found = tc.waitForObject("*learning tester*enabled*", defaultWaitTimeout)
	if !found {
		t.Fatal("learning tester should confirm enabled")
	}

	// Check learning state again (should be true)
	if err := tc.sendLine("checklearn"); err != nil {
		t.Fatalf("second checklearn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("second checklearn command did not complete")
	}
	_, found = tc.waitForObject("*learning tester*learning:true*", defaultWaitTimeout)
	if !found {
		t.Fatal("learning should be true after enable")
	}

	// Disable learning
	if err := tc.sendLine("disablelearn"); err != nil {
		t.Fatalf("disablelearn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("disablelearn command did not complete")
	}
	_, found = tc.waitForObject("*learning tester*disabled*", defaultWaitTimeout)
	if !found {
		t.Fatal("learning tester should confirm disabled")
	}

	// Check learning state again (should be false)
	if err := tc.sendLine("checklearn"); err != nil {
		t.Fatalf("third checklearn command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("third checklearn command did not complete")
	}
	_, found = tc.waitForObject("*learning tester*learning:false*", defaultWaitTimeout)
	if !found {
		t.Fatal("learning should be false after disable")
	}
}

// TestEmitWithChallenges tests emit() with skill challenges.
func TestEmitWithChallenges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "emitChallenges"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// High-perception receiver - has 200 perception, should receive challenged emit
	highPercPath := uniqueSourcePath("eagle_receiver")
	highPercReceiverSource := `setDescriptions([{Short: 'eagle orb (waiting)'}]);
setSkills({perception: {Practical: 200, Theoretical: 200}});
addCallback('secret', ['emit'], (msg) => {
	setDescriptions([{Short: 'eagle orb (got: ' + msg.secret + ')'}]);
});
`
	if err := ts.WriteSource(highPercPath, highPercReceiverSource); err != nil {
		t.Fatalf("failed to create %s: %v", highPercPath, err)
	}

	// Low-perception receiver - has 1 perception, should NOT receive challenged emit with level 50
	lowPercPath := uniqueSourcePath("dim_receiver")
	lowPercReceiverSource := `setDescriptions([{Short: 'dim orb (waiting)'}]);
setSkills({perception: {Practical: 1, Theoretical: 1}});
addCallback('secret', ['emit'], (msg) => {
	setDescriptions([{Short: 'dim orb (got: ' + msg.secret + ')'}]);
});
`
	if err := ts.WriteSource(lowPercPath, lowPercReceiverSource); err != nil {
		t.Fatalf("failed to create %s: %v", lowPercPath, err)
	}

	// Sender emits with perception challenge at level 50
	senderPath := uniqueSourcePath("challenge_sender")
	challengeSenderSource := `setDescriptions([{Short: 'whisperer orb'}]);
addCallback('whisper', ['action'], (msg) => {
	const parts = msg.Line.split(' ');
	const targetId = parts[1];
	emit(targetId, 'secret', {secret: 'hidden'}, {Skills: {perception: true}, Level: 50});
	setDescriptions([{Short: 'whisperer orb (sent)'}]);
});
`
	if err := ts.WriteSource(senderPath, challengeSenderSource); err != nil {
		t.Fatalf("failed to create %s: %v", senderPath, err)
	}

	// Create receivers
	eagleID, err := tc.createObject(highPercPath)
	if err != nil {
		t.Fatalf("create eagle_receiver: %v", err)
	}

	dimID, err := tc.createObject(lowPercPath)
	if err != nil {
		t.Fatalf("create dim_receiver: %v", err)
	}

	// Create sender
	if _, err := tc.createObject(senderPath); err != nil {
		t.Fatalf("create challenge_sender: %v", err)
	}

	// Whisper to the high-perception receiver - should succeed
	if err := tc.sendLine(fmt.Sprintf("whisper %s", eagleID)); err != nil {
		t.Fatalf("whisper to eagle: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("whisper to eagle did not complete")
	}

	// Eagle should receive the secret
	output, found := tc.waitForLookMatch("eagle orb (got: hidden)", defaultWaitTimeout)
	if !found {
		t.Fatalf("high-perception receiver should have received challenged emit: %q", output)
	}

	// Whisper to the low-perception receiver - should fail (no event received)
	if err := tc.sendLine(fmt.Sprintf("whisper %s", dimID)); err != nil {
		t.Fatalf("whisper to dim: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("whisper to dim did not complete")
	}

	// Dim should NOT have received the secret (should still be waiting)
	if err := tc.sendLine("look"); err != nil {
		t.Fatalf("look command: %v", err)
	}
	output, _ = tc.waitForPrompt(defaultWaitTimeout)
	if strings.Contains(output, "dim orb (got:") {
		t.Fatalf("low-perception receiver should NOT have received challenged emit: %q", output)
	}
	if !strings.Contains(output, "dim orb (waiting)") {
		t.Fatalf("dim orb should still be waiting: %q", output)
	}
}

// TestEmitToLocation tests emitToLocation() JS API.
func TestEmitToLocation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "emitToLoc"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a broadcast room
	broadcastRoomPath := uniqueSourcePath("broadcast_room")
	broadcastRoomSource := `setDescriptions([{Short: 'broadcast chamber', Long: 'A room for broadcasting.'}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(broadcastRoomPath, broadcastRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", broadcastRoomPath, err)
	}
	broadcastRoomID, err := tc.createObject(broadcastRoomPath)
	if err != nil {
		t.Fatalf("create broadcast_room: %v", err)
	}

	// Enter the broadcast room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", broadcastRoomID)); err != nil {
		t.Fatalf("/enter broadcast room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter broadcast room did not complete")
	}

	// Listener 1 - receives broadcasts
	listener1Path := uniqueSourcePath("listener1")
	listener1Source := `setDescriptions([{Short: 'listener alpha (idle)'}]);
addCallback('announce', ['emit'], (msg) => {
	setDescriptions([{Short: 'listener alpha (heard: ' + msg.Data.message + ')'}]);
});
`
	if err := ts.WriteSource(listener1Path, listener1Source); err != nil {
		t.Fatalf("failed to create %s: %v", listener1Path, err)
	}
	if _, err := tc.createObject(listener1Path); err != nil {
		t.Fatalf("create listener1: %v", err)
	}

	// Listener 2 - also receives broadcasts
	listener2Path := uniqueSourcePath("listener2")
	listener2Source := `setDescriptions([{Short: 'listener beta (idle)'}]);
addCallback('announce', ['emit'], (msg) => {
	setDescriptions([{Short: 'listener beta (heard: ' + msg.Data.message + ')'}]);
});
`
	if err := ts.WriteSource(listener2Path, listener2Source); err != nil {
		t.Fatalf("failed to create %s: %v", listener2Path, err)
	}
	if _, err := tc.createObject(listener2Path); err != nil {
		t.Fatalf("create listener2: %v", err)
	}

	// Broadcaster - uses emitToLocation to broadcast to all in the room
	broadcasterPath := uniqueSourcePath("broadcaster")
	broadcasterSource := `setDescriptions([{Short: 'broadcaster orb'}]);
addCallback('broadcast', ['action'], (msg) => {
	emitToLocation(getLocation(), 'announce', {message: 'hello all'});
	setDescriptions([{Short: 'broadcaster orb (sent)'}]);
});
`
	if err := ts.WriteSource(broadcasterPath, broadcasterSource); err != nil {
		t.Fatalf("failed to create %s: %v", broadcasterPath, err)
	}
	if _, err := tc.createObject(broadcasterPath); err != nil {
		t.Fatalf("create broadcaster: %v", err)
	}

	// Issue the broadcast command
	if err := tc.sendLine("broadcast"); err != nil {
		t.Fatalf("broadcast command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("broadcast command did not complete")
	}

	// Both listeners should receive the broadcast
	output, found := tc.waitForLookMatchFunc(func(s string) bool {
		return strings.Contains(s, "listener alpha (heard: hello all)") &&
			strings.Contains(s, "listener beta (heard: hello all)")
	}, defaultWaitTimeout)
	if !found {
		t.Fatalf("both listeners should have received broadcast: %q", output)
	}
}

// TestEmitToLocationWithChallenges tests emitToLocation() with skill challenges.
func TestEmitToLocationWithChallenges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "emitToLocChal"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a broadcast room for this test
	broadcastRoomPath := uniqueSourcePath("chal_broadcast_room")
	broadcastRoomSource := `setDescriptions([{Short: 'telepathy chamber', Long: 'A room for telepathic broadcasts.'}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(broadcastRoomPath, broadcastRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", broadcastRoomPath, err)
	}
	broadcastRoomID, err := tc.createObject(broadcastRoomPath)
	if err != nil {
		t.Fatalf("create chal_broadcast_room: %v", err)
	}

	// Enter the broadcast room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", broadcastRoomID)); err != nil {
		t.Fatalf("/enter broadcast room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter broadcast room did not complete")
	}

	// Sensitive ear - high telepathy, should receive
	sensitiveEarPath := uniqueSourcePath("sensitive_ear")
	sensitiveEarSource := `setDescriptions([{Short: 'sensitive ear (idle)'}]);
setSkills({telepathy: {Practical: 150, Theoretical: 150}});
addCallback('mindcast', ['emit'], (msg) => {
	setDescriptions([{Short: 'sensitive ear (heard: ' + msg.Data.thought + ')'}]);
});
`
	if err := ts.WriteSource(sensitiveEarPath, sensitiveEarSource); err != nil {
		t.Fatalf("failed to create %s: %v", sensitiveEarPath, err)
	}
	if _, err := tc.createObject(sensitiveEarPath); err != nil {
		t.Fatalf("create sensitive_ear: %v", err)
	}

	// Deaf ear - low telepathy, should NOT receive
	deafEarPath := uniqueSourcePath("deaf_ear")
	deafEarSource := `setDescriptions([{Short: 'deaf ear (idle)'}]);
setSkills({telepathy: {Practical: 5, Theoretical: 5}});
addCallback('mindcast', ['emit'], (msg) => {
	setDescriptions([{Short: 'deaf ear (heard: ' + msg.Data.thought + ')'}]);
});
`
	if err := ts.WriteSource(deafEarPath, deafEarSource); err != nil {
		t.Fatalf("failed to create %s: %v", deafEarPath, err)
	}
	if _, err := tc.createObject(deafEarPath); err != nil {
		t.Fatalf("create deaf_ear: %v", err)
	}

	// Telepathic broadcaster - uses emitToLocation with telepathy challenge
	telepathPath := uniqueSourcePath("telepath")
	telepathSource := `setDescriptions([{Short: 'telepath orb'}]);
addCallback('mindspeak', ['action'], (msg) => {
	emitToLocation(getLocation(), 'mindcast', {thought: 'secret thought'}, {Skills: {telepathy: true}, Level: 50});
	setDescriptions([{Short: 'telepath orb (sent)'}]);
});
`
	if err := ts.WriteSource(telepathPath, telepathSource); err != nil {
		t.Fatalf("failed to create %s: %v", telepathPath, err)
	}
	if _, err := tc.createObject(telepathPath); err != nil {
		t.Fatalf("create telepath: %v", err)
	}

	// Issue the telepathic broadcast
	if err := tc.sendLine("mindspeak"); err != nil {
		t.Fatalf("mindspeak command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("mindspeak command did not complete")
	}

	// Only the sensitive ear should receive the telepathic broadcast
	output, found := tc.waitForLookMatch("sensitive ear (heard: secret thought)", defaultWaitTimeout)
	if !found {
		t.Fatalf("high-telepathy listener should have received challenged broadcast: %q", output)
	}

	// The deaf ear should NOT have received the broadcast (still idle)
	if strings.Contains(output, "deaf ear (heard:") {
		t.Fatalf("low-telepathy listener should NOT have received challenged broadcast: %q", output)
	}
	if !strings.Contains(output, "deaf ear (idle)") {
		t.Fatalf("deaf ear should still be idle: %q", output)
	}
}

// TestEmitToLocationNeighbourhood tests emitToLocation() propagating to neighbouring rooms.
func TestEmitToLocationNeighbourhood(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two connected rooms
	roomAPath := uniqueSourcePath("neigh_room_a")
	roomBPath := uniqueSourcePath("neigh_room_b")

	// Create empty sources first
	if err := ts.WriteSource(roomAPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomAPath, err)
	}
	if err := ts.WriteSource(roomBPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomBPath, err)
	}

	roomAID, err := tc.createObject(roomAPath)
	if err != nil {
		t.Fatalf("create room A: %v", err)
	}
	roomBID, err := tc.createObject(roomBPath)
	if err != nil {
		t.Fatalf("create room B: %v", err)
	}

	// Update room sources with exits pointing to each other
	roomASource := fmt.Sprintf(`setDescriptions([{Short: 'Room Alpha', Unique: true}]);
setExits([{Descriptions: [{Short: 'east'}], Destination: '%s'}]);
`, roomBID)
	if err := ts.WriteSource(roomAPath, roomASource); err != nil {
		t.Fatalf("failed to update %s: %v", roomAPath, err)
	}

	roomBSource := fmt.Sprintf(`setDescriptions([{Short: 'Room Beta', Unique: true}]);
setExits([{Descriptions: [{Short: 'west'}], Destination: '%s'}]);
`, roomAID)
	if err := ts.WriteSource(roomBPath, roomBSource); err != nil {
		t.Fatalf("failed to update %s: %v", roomBPath, err)
	}

	// Enter room A
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Create listener in room A - should receive with Perspective.Here=true
	listenerAPath := uniqueSourcePath("listener_a")
	listenerASource := `setDescriptions([{Short: 'listener A (idle)'}]);
addCallback('shout', ['emit'], (msg) => {
	if (msg.Perspective && msg.Perspective.Here) {
		setDescriptions([{Short: 'listener A (heard here: ' + msg.Data.text + ')'}]);
	} else if (msg.Perspective && msg.Perspective.Exit) {
		setDescriptions([{Short: 'listener A (heard from ' + msg.Perspective.Exit.Descriptions[0].Short + ': ' + msg.Data.text + ')'}]);
	} else {
		setDescriptions([{Short: 'listener A (heard: ' + msg.Data.text + ')'}]);
	}
});
`
	if err := ts.WriteSource(listenerAPath, listenerASource); err != nil {
		t.Fatalf("failed to create %s: %v", listenerAPath, err)
	}
	if _, err := tc.createObject(listenerAPath); err != nil {
		t.Fatalf("create listener A: %v", err)
	}

	// Create listener in room B - should receive with Perspective.Exit="west" (exit back to room A)
	listenerBPath := uniqueSourcePath("listener_b")
	listenerBSource := `setDescriptions([{Short: 'listener B (idle)'}]);
addCallback('shout', ['emit'], (msg) => {
	if (msg.Perspective && msg.Perspective.Here) {
		setDescriptions([{Short: 'listener B (heard here: ' + msg.Data.text + ')'}]);
	} else if (msg.Perspective && msg.Perspective.Exit) {
		setDescriptions([{Short: 'listener B (heard from ' + msg.Perspective.Exit.Descriptions[0].Short + ': ' + msg.Data.text + ')'}]);
	} else {
		setDescriptions([{Short: 'listener B (heard: ' + msg.Data.text + ')'}]);
	}
});
`
	if err := ts.WriteSource(listenerBPath, listenerBSource); err != nil {
		t.Fatalf("failed to create %s: %v", listenerBPath, err)
	}
	// Move to room B to create listener there
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B did not complete")
	}
	if _, err := tc.createObject(listenerBPath); err != nil {
		t.Fatalf("create listener B: %v", err)
	}

	// Go back to room A and create a shouter
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A again: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A again did not complete")
	}

	shouterPath := uniqueSourcePath("shouter")
	shouterSource := fmt.Sprintf(`setDescriptions([{Short: 'shouter (idle)'}]);
addCallback('yell', ['action'], (msg) => {
	emitToLocation('%s', 'shout', {text: 'Hello!'});
	setDescriptions([{Short: 'shouter (yelled)'}]);
});
`, roomAID)
	if err := ts.WriteSource(shouterPath, shouterSource); err != nil {
		t.Fatalf("failed to create %s: %v", shouterPath, err)
	}
	if _, err := tc.createObject(shouterPath); err != nil {
		t.Fatalf("create shouter: %v", err)
	}

	// Issue the yell command
	if err := tc.sendLine("yell"); err != nil {
		t.Fatalf("yell command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("yell command did not complete")
	}

	// Listener A should have heard with source.here=true
	output, found := tc.waitForLookMatch("listener A (heard here: Hello!)", defaultWaitTimeout)
	if !found {
		t.Fatalf("listener A should have heard with source.here: %q", output)
	}

	// Check listener B in room B
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B to check: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B to check did not complete")
	}

	// Listener B should have heard with source.exit="west" (the exit from B back to A)
	output, found = tc.waitForLookMatch("listener B (heard from west: Hello!)", defaultWaitTimeout)
	if !found {
		t.Fatalf("listener B should have heard with source.exit=west: %q", output)
	}
}

// TestTransmitChallenges tests that TransmitChallenges on exits filter who can perceive events.
// The challenge direction is source→observer: the exit FROM source TO observer determines filtering.
func TestTransmitChallenges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two connected rooms where the exit FROM A TO B has TransmitChallenges
	roomAPath := uniqueSourcePath("transmit_room_a")
	roomBPath := uniqueSourcePath("transmit_room_b")

	// Create empty sources first
	if err := ts.WriteSource(roomAPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomAPath, err)
	}
	if err := ts.WriteSource(roomBPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomBPath, err)
	}

	roomAID, err := tc.createObject(roomAPath)
	if err != nil {
		t.Fatalf("create room A: %v", err)
	}
	roomBID, err := tc.createObject(roomBPath)
	if err != nil {
		t.Fatalf("create room B: %v", err)
	}

	// Room A has an exit to B with TransmitChallenges requiring 'perception' skill level 50
	// This means events FROM A can only reach observers in B if they have perception >= 50
	roomASource := fmt.Sprintf(`setDescriptions([{Short: 'Transmit Room A', Unique: true}]);
setExits([{
	Descriptions: [{Short: 'foggy passage'}],
	Destination: '%s',
	TransmitChallenge: {Skills: {perception: true}, Level: 50}
}]);
`, roomBID)
	if err := ts.WriteSource(roomAPath, roomASource); err != nil {
		t.Fatalf("failed to update %s: %v", roomAPath, err)
	}

	// Room B has a normal exit back to A (no TransmitChallenges)
	roomBSource := fmt.Sprintf(`setDescriptions([{Short: 'Transmit Room B', Unique: true}]);
setExits([{Descriptions: [{Short: 'clear passage'}], Destination: '%s'}]);
`, roomAID)
	if err := ts.WriteSource(roomBPath, roomBSource); err != nil {
		t.Fatalf("failed to update %s: %v", roomBPath, err)
	}

	// Enter room A
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Create a skilled listener in room B (perception 150 - passes the challenge)
	skilledListenerPath := uniqueSourcePath("skilled_listener")
	skilledListenerSource := `setDescriptions([{Short: 'skilled listener (idle)'}]);
setSkills({perception: {Practical: 150, Theoretical: 150}});
addCallback('shout', ['emit'], (msg) => {
	if (msg.Perspective && msg.Perspective.Exit) {
		setDescriptions([{Short: 'skilled listener (heard: ' + msg.Data.text + ')'}]);
	}
});
`
	if err := ts.WriteSource(skilledListenerPath, skilledListenerSource); err != nil {
		t.Fatalf("failed to create %s: %v", skilledListenerPath, err)
	}

	// Create an unskilled listener in room B (no perception - fails the challenge)
	unskilledListenerPath := uniqueSourcePath("unskilled_listener")
	unskilledListenerSource := `setDescriptions([{Short: 'unskilled listener (idle)'}]);
addCallback('shout', ['emit'], (msg) => {
	if (msg.Perspective && msg.Perspective.Exit) {
		setDescriptions([{Short: 'unskilled listener (heard: ' + msg.Data.text + ')'}]);
	}
});
`
	if err := ts.WriteSource(unskilledListenerPath, unskilledListenerSource); err != nil {
		t.Fatalf("failed to create %s: %v", unskilledListenerPath, err)
	}

	// Create a broadcaster in room A that shouts to its location
	broadcasterPath := uniqueSourcePath("transmit_broadcaster")
	broadcasterSource := fmt.Sprintf(`setDescriptions([{Short: 'broadcaster'}]);
addCallback('broadcast', ['action'], () => {
	emitToLocation('%s', 'shout', {text: 'Hello!'});
});
`, roomAID)
	if err := ts.WriteSource(broadcasterPath, broadcasterSource); err != nil {
		t.Fatalf("failed to create %s: %v", broadcasterPath, err)
	}
	if _, err := tc.createObject(broadcasterPath); err != nil {
		t.Fatalf("create broadcaster: %v", err)
	}

	// Enter room B to create listeners there
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B did not complete")
	}

	if _, err := tc.createObject(skilledListenerPath); err != nil {
		t.Fatalf("create skilled listener: %v", err)
	}
	if _, err := tc.createObject(unskilledListenerPath); err != nil {
		t.Fatalf("create unskilled listener: %v", err)
	}

	// Go back to room A to trigger the broadcast (action events require being in same room)
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A for broadcast: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A for broadcast did not complete")
	}

	// Trigger the broadcast by typing the action command
	if err := tc.sendLine("broadcast"); err != nil {
		t.Fatalf("broadcast command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("broadcast command did not complete")
	}

	// Go to room B to check the listeners
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B to check: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B to check did not complete")
	}

	// Wait and verify: skilled listener should have heard
	output, found := tc.waitForLookMatch("skilled listener (heard: Hello!)", defaultWaitTimeout)
	if !found {
		t.Fatalf("skilled listener should have heard through the foggy passage: %q", output)
	}

	// Unskilled listener should NOT have heard (still idle)
	if err := tc.sendLine("look"); err != nil {
		t.Fatalf("look: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("look did not complete")
	}
	if strings.Contains(output, "unskilled listener (heard:") {
		t.Fatalf("unskilled listener should NOT have heard through the foggy passage (lacks perception skill): %q", output)
	}
	if !strings.Contains(output, "unskilled listener (idle)") {
		t.Fatalf("unskilled listener should still be idle: %q", output)
	}
}

// TestMovementEvents tests movement event notifications.
func TestMovementEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "movementEvents"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a destination room for movement
	destRoomPath := uniqueSourcePath("movement_dest")
	destRoomSource := `setDescriptions([{Short: 'Movement Destination', Unique: true}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(destRoomPath, destRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", destRoomPath, err)
	}
	destRoomID, err := tc.createObject(destRoomPath)
	if err != nil {
		t.Fatalf("create dest room: %v", err)
	}

	// Observer updates its description when it sees movement
	observerPath := uniqueSourcePath("observer")
	observerSource := `setDescriptions([{Short: 'watcher orb (watching)'}]);
addCallback('movement', ['emit'], (msg) => {
	const id = msg.Object ? msg.Object.ID : 'unknown';
	setDescriptions([{Short: 'watcher orb (saw: ' + id + ')'}]);
});
`
	if err := ts.WriteSource(observerPath, observerSource); err != nil {
		t.Fatalf("failed to create %s: %v", observerPath, err)
	}

	moveablePath := uniqueSourcePath("moveable")
	moveableSource := `setDescriptions([{Short: 'moveable cube'}]);
`
	if err := ts.WriteSource(moveablePath, moveableSource); err != nil {
		t.Fatalf("failed to create %s: %v", moveablePath, err)
	}

	if _, err := tc.createObject(observerPath); err != nil {
		t.Fatalf("create observer: %v", err)
	}

	moveableID, err := tc.createObject(moveablePath)
	if err != nil {
		t.Fatalf("create moveable: %v", err)
	}

	// Move the moveable to the destination room
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", moveableID, destRoomID)); err != nil {
		t.Fatalf("/move moveable to dest: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move moveable to dest did not complete")
	}

	// Poll with look until observer shows it saw the movement
	output, found := tc.waitForLookMatch("watcher orb (saw: "+moveableID+")", defaultWaitTimeout)
	if !found {
		t.Fatalf("observer should have seen moveable in movement event: %q", output)
	}
}

// TestCustomMovementVerb tests custom movement verbs.
func TestCustomMovementVerb(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two rooms with bidirectional exits so observer sees both source and destination
	roomAID, roomBID := createBidirectionalRooms(t, ts, tc, "scurry", "Mouse Room A", "Mouse Room B", "north", "south")

	// Enter room A to create the object there
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Create an object with a custom movement verb "scurries" in room A
	scurryPath := uniqueSourcePath("scurry")
	scurrySource := `setDescriptions([{Short: 'tiny mouse'}]);
setMovement({Active: true, Verb: 'scurries'});
`
	if err := ts.WriteSource(scurryPath, scurrySource); err != nil {
		t.Fatalf("failed to create %s: %v", scurryPath, err)
	}
	scurryID, err := tc.createObject(scurryPath)
	if err != nil {
		t.Fatalf("create scurry object: %v", err)
	}

	// Move wizard to room B (destination) to observe movement
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B did not complete")
	}

	// Move the scurry object from room A to room B
	// Wizard should see "A tiny mouse scurries in from south."
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", scurryID, roomBID)); err != nil {
		t.Fatalf("/move scurry: %v", err)
	}
	promptOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/move scurry did not complete")
	}
	additionalOutput := tc.readUntil(500*time.Millisecond, func(s string) bool {
		return strings.Contains(s, "scurries")
	})
	combined := promptOutput + additionalOutput
	if !strings.Contains(combined, "scurries") {
		t.Fatalf("movement message should contain custom verb 'scurries': %q", combined)
	}
}

// TestJSMovementRendering tests JS-based movement rendering.
func TestJSMovementRendering(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two rooms with bidirectional exits so observer sees both source and destination
	roomAID, roomBID := createBidirectionalRooms(t, ts, tc, "js_orb", "Orb Room A", "Orb Room B", "north", "south")

	// Enter room A to create the object there
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Create an object that handles its own movement rendering via JS in room A
	// The renderMovement callback returns a {Message: string} object instead of emitting.
	jsOrbPath := uniqueSourcePath("js_orb")
	jsRenderSource := `setDescriptions([{Short: 'glowing orb'}]);
setMovement({Active: false, Verb: ''});

addCallback('renderMovement', ['emit'], (msg) => {
	var text;
	if (msg.Source && msg.Source.Here && msg.Destination && msg.Destination.Exit) {
		text = 'The glowing orb floats away ' + msg.Destination.Exit + ' with an eerie hum.';
	} else if (msg.Destination && msg.Destination.Here && msg.Source && msg.Source.Exit) {
		text = 'A glowing orb drifts in from ' + msg.Source.Exit + ', humming softly.';
	} else if (msg.Destination && msg.Destination.Here) {
		text = 'A glowing orb materializes with a soft pop.';
	} else if (msg.Source && msg.Source.Here) {
		text = 'The glowing orb fades from existence.';
	} else {
		text = 'A glowing orb does something mysterious.';
	}
	return {Message: text};
});
`
	if err := ts.WriteSource(jsOrbPath, jsRenderSource); err != nil {
		t.Fatalf("failed to create %s: %v", jsOrbPath, err)
	}
	jsOrbID, err := tc.createObject(jsOrbPath)
	if err != nil {
		t.Fatalf("create js_orb object: %v", err)
	}

	// Move wizard to room B (destination) to observe movement
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B did not complete")
	}

	// Move the orb from room A to room B
	// Wizard should see JS-rendered "A glowing orb drifts in from south, humming softly."
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", jsOrbID, roomBID)); err != nil {
		t.Fatalf("/move js_orb: %v", err)
	}
	promptOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/move js_orb did not complete")
	}
	additionalOutput := tc.readUntil(500*time.Millisecond, func(s string) bool {
		return strings.Contains(s, "drifts in") || strings.Contains(s, "humming softly")
	})
	combined := promptOutput + additionalOutput
	if !strings.Contains(combined, "drifts in") && !strings.Contains(combined, "humming softly") {
		t.Fatalf("movement message should contain JS-rendered text: %q", combined)
	}
}

// TestGetLocationAndMoveObject tests getLocation() and moveObject() JS APIs.
func TestGetLocationAndMoveObject(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "getLocMove"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a destination room for the teleporter to move from
	destRoomPath := uniqueSourcePath("teleport_dest")
	destRoomSource := `setDescriptions([{Short: 'Teleport Destination', Unique: true}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(destRoomPath, destRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", destRoomPath, err)
	}
	destRoomID, err := tc.createObject(destRoomPath)
	if err != nil {
		t.Fatalf("create dest room: %v", err)
	}

	// Create a teleporter object that can report location and move itself
	teleportPath := uniqueSourcePath("teleporter")
	teleportSource := `setDescriptions([{Short: 'teleporter (ready)'}]);
addCallback('report', ['action'], (msg) => {
	const loc = getLocation();
	setDescriptions([{Short: 'teleporter (at:' + loc.substring(0, 8) + ')'}]);
});
addCallback('teleport', ['action'], (msg) => {
	// Move self to genesis using moveObject (safe, validated movement)
	moveObject(getId(), 'genesis');
	setDescriptions([{Short: 'teleporter (teleported)'}]);
});
`
	if err := ts.WriteSource(teleportPath, teleportSource); err != nil {
		t.Fatalf("failed to create %s: %v", teleportPath, err)
	}
	teleporterID, err := tc.createObject(teleportPath)
	if err != nil {
		t.Fatalf("create teleporter: %v", err)
	}

	// Test getLocation() - report current location
	if err := tc.sendLine("report"); err != nil {
		t.Fatalf("report command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("report command did not complete")
	}
	_, found := tc.waitForObject("*teleporter*at:*", defaultWaitTimeout)
	if !found {
		t.Fatal("teleporter should report location")
	}

	// Move teleporter to the destination room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", destRoomID)); err != nil {
		t.Fatalf("/enter dest room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter dest room did not complete")
	}
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", teleporterID, destRoomID)); err != nil {
		t.Fatalf("/move teleporter: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move teleporter did not complete")
	}

	// Now teleport it back to genesis using moveObject from JS
	if err := tc.sendLine("teleport"); err != nil {
		t.Fatalf("teleport command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("teleport command did not complete")
	}

	// Verify it moved by checking its location via /inspect
	if !tc.waitForLocation(fmt.Sprintf("#%s", teleporterID), "genesis", defaultWaitTimeout) {
		t.Fatal("teleporter should be at genesis after moveObject")
	}
}

// TestGetContent tests getContent() JS API.
func TestGetContent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "getContent"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a container that can report its content count
	containerPath := uniqueSourcePath("content_container")
	containerSource := `setDescriptions([{Short: 'content container (ready)'}]);
addCallback('countitems', ['action'], (msg) => {
	const content = getContent();
	const count = content ? Object.keys(content).length : 0;
	setDescriptions([{Short: 'content container (items:' + count + ')'}]);
});
`
	if err := ts.WriteSource(containerPath, containerSource); err != nil {
		t.Fatalf("failed to create %s: %v", containerPath, err)
	}
	containerID, err := tc.createObject(containerPath)
	if err != nil {
		t.Fatalf("create content_container: %v", err)
	}

	// Count items (should be 0)
	if err := tc.sendLine("countitems"); err != nil {
		t.Fatalf("countitems command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("countitems command did not complete")
	}
	_, found := tc.waitForObject("*content container*items:0*", defaultWaitTimeout)
	if !found {
		t.Fatal("container should have 0 items initially")
	}

	// Create a small item and put it in the container
	itemPath := uniqueSourcePath("tiny_item")
	itemSource := `setDescriptions([{Short: 'tiny item'}]);`
	if err := ts.WriteSource(itemPath, itemSource); err != nil {
		t.Fatalf("failed to create %s: %v", itemPath, err)
	}
	itemID, err := tc.createObject(itemPath)
	if err != nil {
		t.Fatalf("create tiny_item: %v", err)
	}

	// Move item into container using /move command
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", itemID, containerID)); err != nil {
		t.Fatalf("/move item into container: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move item did not complete")
	}

	// Count items again (should be 1)
	if err := tc.sendLine("countitems"); err != nil {
		t.Fatalf("second countitems command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("second countitems command did not complete")
	}
	_, found = tc.waitForObject("*content container*items:1*", defaultWaitTimeout)
	if !found {
		t.Fatal("container should have 1 item after move")
	}
}

// TestAddDelWiz tests /addwiz and /delwiz commands.
func TestAddDelWiz(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Create a unique second user to test granting/revoking wizard status
	testUsername := fmt.Sprintf("wiztest_%d", sourceCounter.Add(1))
	testPassword := "wizpass123"

	tc2, err := createUser(ts.SSHAddr(), testUsername, testPassword)
	if err != nil {
		t.Fatalf("createUser %s: %v", testUsername, err)
	}
	defer tc2.Close()

	// Verify new user is not a wizard (can't use /inspect)
	if err := tc2.sendLine("/inspect"); err != nil {
		t.Fatalf("/inspect as non-wizard: %v", err)
	}
	output, ok := tc2.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/inspect did not complete: %q", output)
	}
	// Non-wizards should NOT see JSON output from /inspect (check for ID field in JSON)
	if strings.Contains(output, "\"ID\":") {
		t.Fatalf("non-wizard should not see /inspect output: %q", output)
	}

	// Grant wizard status using /addwiz (tc is the owner)
	if err := tc.sendLine("/addwiz " + testUsername); err != nil {
		t.Fatalf("/addwiz command: %v", err)
	}
	output, ok = tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/addwiz command did not complete: %q", output)
	}
	if !strings.Contains(output, "Granted wizard privileges") {
		t.Fatalf("/addwiz should confirm grant: %q", output)
	}

	// Reconnect as the test user to pick up wizard status
	tc2.Close()
	tc2, err = loginUser(ts.SSHAddr(), testUsername, testPassword)
	if err != nil {
		t.Fatalf("loginUser %s after /addwiz: %v", testUsername, err)
	}
	defer tc2.Close()

	// Verify the test user can now use /inspect (wizard command)
	if err := tc2.sendLine("/inspect"); err != nil {
		t.Fatalf("/inspect as wizard: %v", err)
	}
	output, ok = tc2.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/inspect as wizard did not complete: %q", output)
	}
	// Wizards should see JSON output from /inspect
	if !strings.Contains(output, "\"ID\":") {
		t.Fatalf("wizard should see /inspect output: %q", output)
	}

	// Revoke wizard status using /delwiz
	output, ok = tc.sendCommand("/delwiz "+testUsername, defaultWaitTimeout)
	if !ok {
		t.Fatalf("/delwiz command did not complete: %q", output)
	}
	if !strings.Contains(output, "Revoked wizard privileges") {
		t.Fatalf("/delwiz should confirm revoke: %q", output)
	}

	// Reconnect to pick up revoked status
	tc2.Close()
	tc2, err = loginUser(ts.SSHAddr(), testUsername, testPassword)
	if err != nil {
		t.Fatalf("loginUser %s after /delwiz: %v", testUsername, err)
	}
	defer tc2.Close()

	// Verify the test user can no longer use /inspect
	if err := tc2.sendLine("/inspect"); err != nil {
		t.Fatalf("/inspect after revoke: %v", err)
	}
	output, ok = tc2.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/inspect after revoke did not complete: %q", output)
	}
	// Revoked user should NOT see JSON output from /inspect
	if strings.Contains(output, "\"ID\":") {
		t.Fatalf("revoked user should not see /inspect output: %q", output)
	}

	// Test that non-owner cannot use /addwiz
	// Grant wizard back to test user (but not owner)
	if err := tc.sendLine("/addwiz " + testUsername); err != nil {
		t.Fatalf("/addwiz to restore: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/addwiz to restore did not complete")
	}

	// Reconnect test user as wizard
	tc2.Close()
	tc2, err = loginUser(ts.SSHAddr(), testUsername, testPassword)
	if err != nil {
		t.Fatalf("loginUser %s as wizard: %v", testUsername, err)
	}
	defer tc2.Close()

	// Try to use /addwiz as non-owner wizard (trying to modify the main test user)
	if err := tc2.sendLine("/addwiz testuser"); err != nil {
		t.Fatalf("/addwiz as non-owner: %v", err)
	}
	output, ok = tc2.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/addwiz as non-owner did not complete: %q", output)
	}
	if !strings.Contains(output, "Only owners") {
		t.Fatalf("non-owner should be denied /addwiz: %q", output)
	}

	// Try to use /delwiz as non-owner wizard
	if err := tc2.sendLine("/delwiz testuser"); err != nil {
		t.Fatalf("/delwiz as non-owner: %v", err)
	}
	output, ok = tc2.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("/delwiz as non-owner did not complete: %q", output)
	}
	if !strings.Contains(output, "Only owners") {
		t.Fatalf("non-owner should be denied /delwiz: %q", output)
	}
}

// TestRoomAndSiblingActionHandlers tests room and sibling action handlers.
func TestRoomAndSiblingActionHandlers(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "actionHandlers"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a room that handles the "shake" action
	actionRoomPath := uniqueSourcePath("action_room")
	actionRoomSource := `setDescriptions([{Short: 'shaky chamber', Long: 'A small room with unstable walls.'}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
addCallback('shake', ['action'], (msg) => {
	setDescriptions([{Short: 'shaky chamber (shaken by ' + msg.CallerID + ')', Long: 'The walls have just been shaken!'}]);
});
`
	if err := ts.WriteSource(actionRoomPath, actionRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", actionRoomPath, err)
	}

	// Create the room
	actionRoomID, err := tc.createObject(actionRoomPath)
	if err != nil {
		t.Fatalf("create action_room: %v", err)
	}

	// Enter the action room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", actionRoomID)); err != nil {
		t.Fatalf("/enter action_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter action_room did not complete")
	}

	// Issue "shake" command - the room should handle this action
	if err := tc.sendLine("shake"); err != nil {
		t.Fatalf("shake command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("shake command did not complete")
	}

	// Wait for the room's description to update
	output, found := tc.waitForLookMatch("shaky chamber (shaken by "+wizardUser.Object+")", defaultWaitTimeout)
	if !found {
		t.Fatalf("room action handler should have updated description: %q", output)
	}

	// Now test sibling action handler
	// Create an object that handles the "poke" action
	pokeablePath := uniqueSourcePath("pokeable")
	pokeableSource := `setDescriptions([{Short: 'pokeable orb'}]);
addCallback('poke', ['action'], (msg) => {
	setDescriptions([{Short: 'pokeable orb (poked by ' + msg.CallerID + ')'}]);
});
`
	if err := ts.WriteSource(pokeablePath, pokeableSource); err != nil {
		t.Fatalf("failed to create %s: %v", pokeablePath, err)
	}

	// Create the pokeable object (it will be created in our current room)
	if _, err := tc.createObject(pokeablePath); err != nil {
		t.Fatalf("create pokeable: %v", err)
	}

	// Issue "poke" command - the sibling object should handle this action
	if err := tc.sendLine("poke"); err != nil {
		t.Fatalf("poke command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("poke command did not complete")
	}

	// Wait for the sibling's description to update
	output, found = tc.waitForLookMatch("pokeable orb (poked by "+wizardUser.Object+")", defaultWaitTimeout)
	if !found {
		t.Fatalf("sibling action handler should have updated description: %q", output)
	}

	// Return to genesis
	if err := tc.sendLine("out"); err != nil {
		t.Fatalf("out command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("out command did not complete")
	}
}

// TestGetNeighbourhood tests the getNeighbourhood() JS API.
func TestGetNeighbourhood(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis where we have exits to other rooms
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a test room connected to genesis
	neighborRoomPath := uniqueSourcePath("neighbor_room")
	neighborRoomSource := `setDescriptions([{Short: 'Neighbor Room', Unique: true, Long: 'A neighboring room.'}]);
setExits([{Descriptions: [{Short: 'back'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(neighborRoomPath, neighborRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", neighborRoomPath, err)
	}

	neighborRoomID, err := tc.createObject(neighborRoomPath)
	if err != nil {
		t.Fatalf("create neighbor_room: %v", err)
	}

	// Create a scout room (the room we'll be in) with an exit to the neighbor room
	scoutRoomPath := uniqueSourcePath("scout_room")
	scoutRoomSource := fmt.Sprintf(`setDescriptions([{Short: 'Scout Room', Unique: true, Long: 'A room for scouting.'}]);
setExits([
	{Descriptions: [{Short: 'north'}], Destination: '%s'},
	{Descriptions: [{Short: 'out'}], Destination: 'genesis'},
]);
`, neighborRoomID)
	if err := ts.WriteSource(scoutRoomPath, scoutRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", scoutRoomPath, err)
	}

	scoutRoomID, err := tc.createObject(scoutRoomPath)
	if err != nil {
		t.Fatalf("create scout_room: %v", err)
	}

	// Enter the scout room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", scoutRoomID)); err != nil {
		t.Fatalf("/enter scout_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter scout_room did not complete")
	}

	// Create a scout object that uses getNeighbourhood() on a "survey" action
	scoutPath := uniqueSourcePath("scout")
	scoutSource := `setDescriptions([{Short: 'scout drone (idle)'}]);
addCallback('survey', ['action'], (msg) => {
	const hood = getNeighbourhood();
	// Build a report of what we see
	const locName = hood.Location.Container.Descriptions[0].Short;
	const contentCount = hood.Location.Content ? Object.keys(hood.Location.Content).length : 0;
	const neighborKeys = Object.keys(hood.Neighbours || {});
	const neighborCount = neighborKeys.length;
	// Get first neighbor's name if any
	let neighborInfo = 'none';
	if (neighborCount > 0) {
		const firstNeighborLoc = hood.Neighbours[neighborKeys[0]];
		if (firstNeighborLoc && firstNeighborLoc.Container) {
			neighborInfo = firstNeighborLoc.Container.Descriptions[0].Short;
		}
	}
	setDescriptions([{
		Short: 'scout drone (loc:' + locName + ' content:' + contentCount + ' neighbors:' + neighborCount + ' first:' + neighborInfo + ')'
	}]);
});
`
	if err := ts.WriteSource(scoutPath, scoutSource); err != nil {
		t.Fatalf("failed to create %s: %v", scoutPath, err)
	}
	if _, err := tc.createObject(scoutPath); err != nil {
		t.Fatalf("create scout: %v", err)
	}

	// Trigger the survey action
	if err := tc.sendLine("survey"); err != nil {
		t.Fatalf("survey command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("survey command did not complete")
	}

	// Wait for the scout to update its description with neighbourhood info
	// It should see Scout Room as location and have 2 neighbors (neighborRoom and genesis)
	_, found := tc.waitForObject("*scout*loc:Scout Room*content:*neighbors:2*", defaultWaitTimeout)
	if !found {
		t.Fatal("scout did not report neighbourhood info correctly - expected 2 neighbors")
	}

	// Cleanup
	if err := tc.sendLine("out"); err != nil {
		t.Fatalf("out command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("out command did not complete")
	}

	if err := tc.sendLine(fmt.Sprintf("/remove #%s", scoutRoomID)); err != nil {
		t.Fatalf("/remove scout_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove scout_room did not complete")
	}

	if err := tc.sendLine(fmt.Sprintf("/remove #%s", neighborRoomID)); err != nil {
		t.Fatalf("/remove neighbor_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/remove neighbor_room did not complete")
	}
}

// TestDebugLog tests /debug and log() functionality.
func TestDebugLog(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "debugLog"); err != nil {
		t.Fatalf("failed to enter isolated room for debugLog test: %v", err)
	}

	// Create an object that logs when triggered via an action
	sourcePath := uniqueSourcePath("logger")
	loggerSource := `setDescriptions([{Short: 'logger stone'}]);
addCallback('trigger', ['action'], (msg) => {
	log('DEBUG: trigger received with line:', msg.Line);
	setDescriptions([{Short: 'logger stone (triggered)'}]);
});
`
	if err := ts.WriteSource(sourcePath, loggerSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	loggerID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	// Test 1: Without /debug, log output should NOT appear
	if err := tc.sendLine("trigger logger"); err != nil {
		t.Fatalf("trigger without debug: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("trigger without debug did not complete: %q", output)
	}
	// Verify no DEBUG message appears (we're not attached to console)
	if strings.Contains(output, "DEBUG:") {
		t.Fatalf("log output should NOT appear without /debug: %q", output)
	}

	// Wait for object to update its description
	_, found := tc.waitForLookMatch("logger stone (triggered)", defaultWaitTimeout)
	if !found {
		t.Fatal("logger should have updated description after trigger")
	}

	// Reset the logger for the next test (re-upload resets description to untriggered state)
	if err := ts.WriteSource(sourcePath, loggerSource); err != nil {
		t.Fatalf("failed to reset %s: %v", sourcePath, err)
	}

	// Wait for description to reset
	_, found = tc.waitForLookMatchFunc(func(s string) bool {
		return strings.Contains(s, "logger stone") && !strings.Contains(s, "(triggered)")
	}, defaultWaitTimeout)
	if !found {
		t.Fatal("logger should have reset description")
	}

	// Test 2: Attach console with /debug
	output, ok = tc.sendCommand(fmt.Sprintf("/debug #%s", loggerID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/debug command did not complete: %q", output)
	}
	if !strings.Contains(output, "connected to console") {
		t.Fatalf("/debug should show 'connected to console': %q", output)
	}

	// Trigger the logger - now log output should appear
	if err := tc.sendLine("trigger logger"); err != nil {
		t.Fatalf("trigger with debug: %v", err)
	}

	// Wait for output that includes the DEBUG message
	// The log output appears asynchronously, so we poll
	found = waitForCondition(defaultWaitTimeout, 100*time.Millisecond, func() bool {
		output = tc.readUntil(200*time.Millisecond, func(s string) bool {
			return strings.Contains(s, "DEBUG:")
		})
		return strings.Contains(output, "DEBUG: trigger received with line:")
	})
	if !found {
		t.Fatalf("log output should appear with /debug attached: %q", output)
	}

	// Wait for prompt after the action completes
	tc.waitForPrompt(defaultWaitTimeout)

	// Test 3: Detach with /undebug
	output, ok = tc.sendCommand(fmt.Sprintf("/undebug #%s", loggerID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/undebug command did not complete: %q", output)
	}
	if !strings.Contains(output, "disconnected from console") {
		t.Fatalf("/undebug should show 'disconnected from console': %q", output)
	}

	// Reset the logger again
	if err := ts.WriteSource(sourcePath, loggerSource); err != nil {
		t.Fatalf("failed to reset %s again: %v", sourcePath, err)
	}

	// Wait for description to reset
	_, found = tc.waitForLookMatchFunc(func(s string) bool {
		return strings.Contains(s, "logger stone") && !strings.Contains(s, "(triggered)")
	}, defaultWaitTimeout)
	if !found {
		t.Fatal("logger should have reset description again")
	}

	// Trigger again - log output should NOT appear anymore
	output, ok = tc.sendCommand("trigger logger", defaultWaitTimeout)
	if !ok {
		t.Fatalf("trigger after undebug did not complete: %q", output)
	}
	if strings.Contains(output, "DEBUG:") {
		t.Fatalf("log output should NOT appear after /undebug: %q", output)
	}
}

// TestDebugLogBuffer tests that /debug shows buffered console output from before connecting.
func TestDebugLogBuffer(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "debugLogBuffer"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create an object that logs multiple messages when triggered
	sourcePath := uniqueSourcePath("buffer_logger")
	loggerSource := `setDescriptions([{Short: 'buffer logger'}]);
addCallback('logmany', ['action'], (msg) => {
	log('BUFFERED: message one');
	log('BUFFERED: message two');
	log('BUFFERED: message three');
	setDescriptions([{Short: 'buffer logger (logged)'}]);
});
`
	if err := ts.WriteSource(sourcePath, loggerSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}

	loggerID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create buffer_logger: %v", err)
	}

	// Trigger the logger WITHOUT being connected to /debug
	// This will buffer the messages
	if err := tc.sendLine("logmany buffer"); err != nil {
		t.Fatalf("logmany: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("logmany did not complete")
	}

	// Wait for the object to update
	_, found := tc.waitForLookMatch("buffer logger (logged)", defaultWaitTimeout)
	if !found {
		t.Fatal("buffer logger should have updated description")
	}

	// Now connect with /debug - should see buffered messages
	output, ok := tc.sendCommand(fmt.Sprintf("/debug #%s", loggerID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/debug command did not complete: %q", output)
	}

	// Check that we see the buffered messages
	if !strings.Contains(output, "buffered console output") {
		t.Fatalf("/debug should show 'buffered console output' header: %q", output)
	}
	if !strings.Contains(output, "BUFFERED: message one") {
		t.Fatalf("/debug should show first buffered message: %q", output)
	}
	if !strings.Contains(output, "BUFFERED: message two") {
		t.Fatalf("/debug should show second buffered message: %q", output)
	}
	if !strings.Contains(output, "BUFFERED: message three") {
		t.Fatalf("/debug should show third buffered message: %q", output)
	}
	if !strings.Contains(output, "end of buffer") {
		t.Fatalf("/debug should show 'end of buffer' footer: %q", output)
	}
	if !strings.Contains(output, "connected to console") {
		t.Fatalf("/debug should show 'connected to console': %q", output)
	}

	// Clean up
	tc.sendCommand(fmt.Sprintf("/undebug #%s", loggerID), defaultWaitTimeout)
}

// TestSkillConfig tests getSkillConfig() and updateSkillConfig() JS APIs.
func TestSkillConfig(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "skillConfig"); err != nil {
		t.Fatalf("failed to enter isolated room for skillConfig test: %v", err)
	}

	// Create an object that can query and set skill configs
	sourcePath := uniqueSourcePath("skill_config_test")
	// Use unique skill name to avoid conflicts with other tests
	skillName := fmt.Sprintf("TestConfigSkill_%d", sourceCounter.Load())
	// Default config: Forget=5184000 (60*24*3600 seconds = 2 months), Recharge=0, Reuse=0
	skillConfigSource := fmt.Sprintf(`setDescriptions([{Short: 'skill config tester (ready)'}]);
addCallback('getconfig', ['action'], (msg) => {
	const config = getSkillConfig('%s');
	// Config always exists (defaults if not explicitly set)
	setDescriptions([{Short: 'skill config tester (config:forget=' + config.Forget + ')'}]);
});
addCallback('setconfig', ['action'], (msg) => {
	// Set a new config
	setSkillConfig('%s', {Forget: 3600, Recharge: 1000, Reuse: 0});
	setDescriptions([{Short: 'skill config tester (set:done)'}]);
});
addCallback('updateconfig', ['action'], (msg) => {
	// Update existing config
	const oldConfig = getSkillConfig('%s');
	setSkillConfig('%s', {Forget: 7200, Recharge: oldConfig.Recharge, Reuse: oldConfig.Reuse});
	setDescriptions([{Short: 'skill config tester (update:done)'}]);
});
`, skillName, skillName, skillName, skillName)
	if err := ts.WriteSource(sourcePath, skillConfigSource); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create skill_config_test: %v", err)
	}

	// First query - should return default config (Forget=5184000)
	if err := tc.sendLine("getconfig"); err != nil {
		t.Fatalf("getconfig command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("getconfig command did not complete")
	}
	_, found := tc.waitForObject("*skill config tester*config:forget=5184000*", defaultWaitTimeout)
	if !found {
		t.Fatal("skill config should return default initially (Forget=5184000)")
	}

	// Set the config
	if err := tc.sendLine("setconfig"); err != nil {
		t.Fatalf("setconfig command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("setconfig command did not complete")
	}
	_, found = tc.waitForObject("*skill config tester*set:done*", defaultWaitTimeout)
	if !found {
		t.Fatal("setSkillConfig should complete successfully")
	}

	// Query again - should now have value
	if err := tc.sendLine("getconfig"); err != nil {
		t.Fatalf("second getconfig command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("second getconfig command did not complete")
	}
	_, found = tc.waitForObject("*skill config tester*config:forget=3600*", defaultWaitTimeout)
	if !found {
		t.Fatal("skill config should have Forget=3600 after set")
	}

	// Update the config
	if err := tc.sendLine("updateconfig"); err != nil {
		t.Fatalf("updateconfig command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("updateconfig command did not complete")
	}
	_, found = tc.waitForObject("*skill config tester*update:done*", defaultWaitTimeout)
	if !found {
		t.Fatal("setSkillConfig should complete successfully for update")
	}

	// Verify update took effect
	if err := tc.sendLine("getconfig"); err != nil {
		t.Fatalf("third getconfig command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("third getconfig command did not complete")
	}
	_, found = tc.waitForObject("*skill config tester*config:forget=7200*", defaultWaitTimeout)
	if !found {
		t.Fatal("skill config should have Forget=7200 after update")
	}
}

// TestWizardCommands tests basic wizard commands: /inspect, /ls, /create.
func TestWizardCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a source file for an object
	boxPath := uniqueSourcePath("box")
	boxSource := `// A simple box
setDescriptions([{
	Short: 'wooden box',
	Long: 'A simple wooden box.',
}]);
`
	if err := ts.WriteSource(boxPath, boxSource); err != nil {
		t.Fatalf("failed to create %s: %v", boxPath, err)
	}

	// Test /create
	boxID, err := tc.createObject(boxPath)
	if err != nil {
		t.Fatalf("create box: %v", err)
	}

	// Test /inspect on the created object
	if err := tc.sendLine(fmt.Sprintf("/inspect #%s", boxID)); err != nil {
		t.Fatalf("/inspect command: %v", err)
	}
	inspectOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/inspect command did not complete")
	}
	if !strings.Contains(inspectOutput, "wooden box") {
		t.Fatalf("/inspect should show object description: %q", inspectOutput)
	}

	// Test /ls on a file - verify output contains the box source file
	if err := tc.sendLine(fmt.Sprintf("/ls %s", boxPath)); err != nil {
		t.Fatalf("/ls command: %v", err)
	}
	lsOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/ls command did not complete")
	}
	// /ls on a file path should show the file
	if !strings.Contains(lsOutput, "box") {
		t.Fatalf("/ls output should reference the box file: %q", lsOutput)
	}

	// Test /ls on root directory
	if err := tc.sendLine("/ls /"); err != nil {
		t.Fatalf("/ls / command: %v", err)
	}
	lsRootOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/ls / command did not complete")
	}
	// Root should show tree-style output with directories (trailing /)
	if !strings.Contains(lsRootOutput, "/") || !strings.Contains(lsRootOutput, "items)") {
		t.Fatalf("/ls / should show tree-style output with directories: %q", lsRootOutput)
	}

	// Test /ls on a subdirectory (create one first with a nested source)
	nestedPath := uniqueSourcePath("subdir/nested_file")
	nestedSource := `setDescriptions([{Short: 'nested object'}]);`
	if err := ts.WriteSource(nestedPath, nestedSource); err != nil {
		t.Fatalf("failed to create %s: %v", nestedPath, err)
	}
	// Get the directory part
	dirPath := nestedPath[:strings.LastIndex(nestedPath, "/")]
	if err := tc.sendLine(fmt.Sprintf("/ls %s", dirPath)); err != nil {
		t.Fatalf("/ls dir command: %v", err)
	}
	lsDirOutput, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("/ls dir command did not complete")
	}
	// Should show the nested file
	if !strings.Contains(lsDirOutput, "nested_file") {
		t.Fatalf("/ls on directory should show files within: %q", lsDirOutput)
	}
}

// TestEnterExitCommands tests /enter and /exit wizard movement commands.
func TestEnterExitCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Create a test room
	roomPath := uniqueSourcePath("enter_test_room")
	roomSource := `setDescriptions([{
	Short: 'Enter Test Room',
	Unique: true,
	Long: 'A room for testing /enter and /exit.',
}]);
`
	if err := ts.WriteSource(roomPath, roomSource); err != nil {
		t.Fatalf("failed to create %s: %v", roomPath, err)
	}
	roomID, err := tc.createObject(roomPath)
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	// Move into the room using /enter
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomID)); err != nil {
		t.Fatalf("/enter command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter command did not complete")
	}

	// Verify user is in the room
	if !tc.waitForLocation("", roomID, defaultWaitTimeout) {
		t.Fatal("user did not move to room via /enter")
	}

	// Exit back out using /exit
	if err := tc.sendLine("/exit"); err != nil {
		t.Fatalf("/exit command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/exit command did not complete")
	}

	// Verify user is back in genesis
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("user did not return to genesis via /exit")
	}
}

// TestLookCommand tests the look command with room descriptions, contents, and exits.
func TestLookCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Ensure we're in genesis first
	if err := tc.sendLine("/enter #genesis"); err != nil {
		t.Fatalf("/enter genesis: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter genesis did not complete")
	}

	// Test look in genesis
	output, ok := tc.waitForLookMatch("Black cosmos", defaultWaitTimeout)
	if !ok {
		t.Fatalf("look did not show genesis room name: %q", output)
	}
	if !strings.Contains(output, "darkness") {
		t.Fatalf("look did not show genesis long description: %q", output)
	}

	// Create a room with details and an exit
	lookRoomPath := uniqueSourcePath("look_test_room")
	lookRoomSource := `setDescriptions([{
	Short: 'Cozy Library',
	Unique: true,
	Long: 'A warm library filled with ancient tomes and comfortable chairs.',
}]);
setExits([{
	Descriptions: [{Short: 'north'}],
	Destination: 'genesis',
}]);
`
	if err := ts.WriteSource(lookRoomPath, lookRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", lookRoomPath, err)
	}
	lookRoomID, err := tc.createObject(lookRoomPath)
	if err != nil {
		t.Fatalf("create lookroom: %v", err)
	}

	// Create an object to place in the room
	bookPath := uniqueSourcePath("book")
	bookSource := `setDescriptions([{
	Short: 'dusty book',
	Unique: false,
	Long: 'An old book covered in dust.',
}]);
`
	if err := ts.WriteSource(bookPath, bookSource); err != nil {
		t.Fatalf("failed to create %s: %v", bookPath, err)
	}
	bookID, err := tc.createObject(bookPath)
	if err != nil {
		t.Fatalf("create book: %v", err)
	}

	// Move the book into the look room
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", bookID, lookRoomID)); err != nil {
		t.Fatalf("/move book to lookroom: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move book to lookroom did not complete")
	}

	// Enter the room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", lookRoomID)); err != nil {
		t.Fatalf("/enter lookroom: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter lookroom did not complete")
	}
	if !tc.waitForLocation("", lookRoomID, defaultWaitTimeout) {
		t.Fatal("user did not move to lookroom")
	}

	// Test look command
	output, ok = tc.waitForLookMatch("Cozy Library", defaultWaitTimeout)
	if !ok {
		t.Fatalf("look did not show room name: %q", output)
	}
	if !strings.Contains(output, "ancient tomes") {
		t.Fatalf("look did not show long description: %q", output)
	}
	if !strings.Contains(output, "dusty book") {
		t.Fatalf("look did not show book in room: %q", output)
	}
	if !strings.Contains(output, "north") {
		t.Fatalf("look did not show exit 'north': %q", output)
	}

	// Test non-wizard movement: use the north exit to go back to genesis
	if err := tc.sendLine("north"); err != nil {
		t.Fatalf("north command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("north command did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("user did not move to genesis via 'north' command")
	}
}

// TestBidirectionalMovement tests non-wizard movement through bidirectional exits.
func TestBidirectionalMovement(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two rooms with bidirectional exits
	roomAID, roomBID := createBidirectionalRooms(t, ts, tc, "bidir", "Room Alpha", "Room Beta", "east", "west")

	// Enter room A
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Verify we're in room A
	output, ok := tc.waitForLookMatch("Room Alpha", defaultWaitTimeout)
	if !ok {
		t.Fatalf("not in Room Alpha: %q", output)
	}

	// Move east to room B using non-wizard movement
	if err := tc.sendLine("east"); err != nil {
		t.Fatalf("east command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("east command did not complete")
	}
	if !tc.waitForLocation("", roomBID, defaultWaitTimeout) {
		t.Fatal("user did not move to room B via 'east' command")
	}

	// Verify we're in room B
	output, ok = tc.waitForLookMatch("Room Beta", defaultWaitTimeout)
	if !ok {
		t.Fatalf("not in Room Beta: %q", output)
	}

	// Move west back to room A
	if err := tc.sendLine("west"); err != nil {
		t.Fatalf("west command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("west command did not complete")
	}
	if !tc.waitForLocation("", roomAID, defaultWaitTimeout) {
		t.Fatal("user did not move back to room A via 'west' command")
	}
}

// TestScanCommand tests the scan command which shows the neighborhood.
func TestScanCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two rooms with bidirectional exits
	roomAID, _ := createBidirectionalRooms(t, ts, tc, "scan", "Scan Room", "Neighbor Room", "south", "north")

	// Enter room A
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Test scan command
	output, ok := tc.waitForScanMatch("Scan Room", defaultWaitTimeout)
	if !ok {
		t.Fatalf("scan did not show current location: %q", output)
	}
	if !strings.Contains(output, "Via exit south") {
		t.Fatalf("scan did not show 'Via exit south': %q", output)
	}
	if !strings.Contains(output, "Neighbor Room") {
		t.Fatalf("scan did not show neighboring room: %q", output)
	}
}

// TestChallengeSystem tests perception and strength skill challenges.
func TestChallengeSystem(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	// Use isolated room to prevent action name collisions
	if _, err := tc.enterIsolatedRoom(ts, "challenge"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	// Create a challenge room with a hidden object and a skill-gated exit
	challengeRoomPath := uniqueSourcePath("challenge_room")
	challengeRoomSource := `setDescriptions([{
	Short: 'Challenge Room',
	Unique: true,
	Long: 'A room for testing the challenge system.',
}]);
setExits([
	{
		Descriptions: [{Short: 'easy'}],
		Destination: 'genesis',
	},
	{
		Descriptions: [{Short: 'locked'}],
		Destination: 'genesis',
		UseChallenge: {Skills: {strength: true}, Level: 100},
	},
]);
`
	if err := ts.WriteSource(challengeRoomPath, challengeRoomSource); err != nil {
		t.Fatalf("failed to create %s: %v", challengeRoomPath, err)
	}
	challengeRoomID, err := tc.createObject(challengeRoomPath)
	if err != nil {
		t.Fatalf("create challenge_room: %v", err)
	}

	// Create a hidden gem that requires high perception to see
	hiddenGemPath := uniqueSourcePath("hidden_gem")
	hiddenGemSource := `setDescriptions([{
	Short: 'hidden gem',
	Long: 'A sparkling gem hidden in the shadows.',
	Challenge: {Skills: {perception: true}, Level: 100},
}]);
`
	if err := ts.WriteSource(hiddenGemPath, hiddenGemSource); err != nil {
		t.Fatalf("failed to create %s: %v", hiddenGemPath, err)
	}
	hiddenGemID, err := tc.createObject(hiddenGemPath)
	if err != nil {
		t.Fatalf("create hidden_gem: %v", err)
	}

	// Move the gem into the challenge room
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", hiddenGemID, challengeRoomID)); err != nil {
		t.Fatalf("/move gem to challenge_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move gem did not complete")
	}
	if !tc.waitForLocation(fmt.Sprintf("#%s", hiddenGemID), challengeRoomID, defaultWaitTimeout) {
		t.Fatal("hidden gem did not move to challenge_room")
	}

	// Enter the challenge room
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", challengeRoomID)); err != nil {
		t.Fatalf("/enter challenge_room: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter challenge_room did not complete")
	}
	if !tc.waitForLocation("", challengeRoomID, defaultWaitTimeout) {
		t.Fatal("user did not move to challenge_room")
	}

	// Test 1: Look should NOT show the hidden gem (user has no perception skill)
	output, ok := tc.waitForLookMatch("Challenge Room", defaultWaitTimeout)
	if !ok {
		t.Fatalf("look did not show challenge room: %q", output)
	}
	if strings.Contains(output, "hidden gem") {
		t.Fatalf("look should NOT show hidden gem without perception skill: %q", output)
	}

	// Test 2: Verify both exits are visible
	if !strings.Contains(output, "easy") {
		t.Fatalf("look did not show 'easy' exit: %q", output)
	}
	if !strings.Contains(output, "locked") {
		t.Fatalf("look did not show 'locked' exit: %q", output)
	}

	// Test 3: Try to use the locked exit (should fail - no strength skill)
	if err := tc.sendLine("locked"); err != nil {
		t.Fatalf("locked exit command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("locked exit command did not complete")
	}
	// Verify user is still in challenge room
	selfInspect, err := tc.inspect("")
	if err != nil {
		t.Fatalf("failed to inspect self: %v", err)
	}
	if selfInspect.GetLocation() != challengeRoomID {
		t.Fatalf("user should still be in challenge_room after failed exit, but is in %q", selfInspect.GetLocation())
	}

	// Test 4: Use the easy exit (should succeed)
	if err := tc.sendLine("easy"); err != nil {
		t.Fatalf("easy exit command: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("easy exit command did not complete")
	}
	if !tc.waitForLocation("", "genesis", defaultWaitTimeout) {
		t.Fatal("user did not move to genesis via 'easy' exit")
	}

	// Clean up - ensure we're back in genesis
	tc.ensureInGenesis(t)
}

// TestSkillsCommand tests the /skills wizard command.
func TestSkillsCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create a test object
	skillTestPath := uniqueSourcePath("skill_test_obj")
	skillTestSource := `setDescriptions([{Short: 'skill test object'}]);`
	if err := ts.WriteSource(skillTestPath, skillTestSource); err != nil {
		t.Fatalf("failed to create %s: %v", skillTestPath, err)
	}
	objID, err := tc.createObject(skillTestPath)
	if err != nil {
		t.Fatalf("create skill_test_obj: %v", err)
	}

	// Test 1: View skills on object with no skills
	output, ok := tc.sendCommand(fmt.Sprintf("/skills #%s", objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/skills command did not complete: %q", output)
	}
	if !strings.Contains(output, "has no skills") {
		t.Fatalf("/skills should show 'has no skills' for object without skills: %q", output)
	}

	// Test 2: Set a skill
	output, ok = tc.sendCommand(fmt.Sprintf("/skills #%s perception 75.5 50.0", objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/skills set command did not complete: %q", output)
	}
	if !strings.Contains(output, "Set perception") || !strings.Contains(output, "75.5") {
		t.Fatalf("/skills set should confirm skill was set: %q", output)
	}

	// Test 3: View skills to verify it was set
	output, ok = tc.sendCommand(fmt.Sprintf("/skills #%s", objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/skills view command did not complete: %q", output)
	}
	if !strings.Contains(output, "perception") || !strings.Contains(output, "75.5") || !strings.Contains(output, "50.0") {
		t.Fatalf("/skills should show the set skill: %q", output)
	}

	// Test 4: Set another skill
	output, ok = tc.sendCommand(fmt.Sprintf("/skills #%s strength 100 80", objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/skills set strength did not complete: %q", output)
	}

	// Test 5: View both skills
	output, ok = tc.sendCommand(fmt.Sprintf("/skills #%s", objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/skills view both did not complete: %q", output)
	}
	if !strings.Contains(output, "perception") || !strings.Contains(output, "strength") {
		t.Fatalf("/skills should show both skills: %q", output)
	}

	// Clean up
	tc.removeObject(t, objID, false)
}

// TestEmitCommand tests the /emit wizard command.
func TestEmitCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create a test object with a callback that updates state when it receives our event
	emitTestPath := uniqueSourcePath("emit_test_obj")
	emitTestSource := `
setDescriptions([{Short: 'emit test object'}]);

addCallback('test_event', ['emit'], (data) => {
    state.received = true;
    state.message = data.message;
});
`
	if err := ts.WriteSource(emitTestPath, emitTestSource); err != nil {
		t.Fatalf("failed to create %s: %v", emitTestPath, err)
	}
	objID, err := tc.createObject(emitTestPath)
	if err != nil {
		t.Fatalf("create emit_test_obj: %v", err)
	}

	// Test 1: Emit an event to the object
	output, ok := tc.sendCommand(fmt.Sprintf(`/emit #%s test_event emit {"message":"hello world"}`, objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/emit command did not complete: %q", output)
	}
	if !strings.Contains(output, "Emitted") {
		t.Fatalf("/emit should confirm event was emitted: %q", output)
	}

	// Test 2: Poll until the callback updates the state
	found := waitForCondition(defaultWaitTimeout, 50*time.Millisecond, func() bool {
		output, ok = tc.sendCommand(fmt.Sprintf("/inspect #%s State", objID), defaultWaitTimeout)
		if !ok {
			return false
		}
		return strings.Contains(output, "received") && strings.Contains(output, "hello world")
	})
	if !found {
		t.Fatalf("/emit callback should have updated state: %q", output)
	}

	// Test 3: Test invalid tag
	output, ok = tc.sendCommand(fmt.Sprintf(`/emit #%s test_event invalid_tag {}`, objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/emit invalid tag did not complete: %q", output)
	}
	if !strings.Contains(output, "invalid tag") {
		t.Fatalf("/emit should reject invalid tag: %q", output)
	}

	// Test 4: Test invalid JSON
	output, ok = tc.sendCommand(fmt.Sprintf(`/emit #%s test_event emit {invalid}`, objID), defaultWaitTimeout)
	if !ok {
		t.Fatalf("/emit invalid JSON did not complete: %q", output)
	}
	if !strings.Contains(output, "invalid JSON") {
		t.Fatalf("/emit should reject invalid JSON: %q", output)
	}

	// Clean up
	tc.removeObject(t, objID, false)
}

// TestMessageEvent tests that message events are printed to connected players.
func TestMessageEvent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	tc.ensureInGenesis(t)

	// Get the wizard's object ID using "self" keyword
	output, ok := tc.sendCommand("/inspect self ID", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/inspect self did not complete: %q", output)
	}
	// Extract the ID from output (it will be a quoted string like "abc123")
	selfID := strings.Trim(strings.TrimSpace(output), `"`)
	if selfID == "" || strings.Contains(selfID, " ") {
		t.Fatalf("failed to extract self ID: %q", output)
	}

	// Send a message event to self
	testMessage := "Hello from message event!"
	if err := tc.sendLine(fmt.Sprintf(`/emit #%s message emit {"Text":"%s"}`, selfID, testMessage)); err != nil {
		t.Fatalf("failed to send /emit: %v", err)
	}

	// Wait for both the emit confirmation and the message to appear
	received := tc.readUntil(defaultWaitTimeout, func(s string) bool {
		return strings.Contains(s, "Emitted") && strings.Contains(s, testMessage)
	})
	if !strings.Contains(received, "Emitted") {
		t.Fatalf("/emit should confirm event was emitted: %q", received)
	}
	if !strings.Contains(received, testMessage) {
		t.Fatalf("message event should be printed to terminal, got: %q", received)
	}
}

// TestErrorCases tests error handling for various invalid inputs.
func TestErrorCases(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	t.Run("CreateNonExistentPath", func(t *testing.T) {
		// Try to create an object from a non-existent source path
		output, ok := tc.sendCommand("/create /nonexistent/path.js", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/create did not complete: %q", output)
		}
		// Should get an error message, not a success with object ID
		if strings.Contains(output, "Created") {
			t.Fatalf("/create should fail for non-existent path: %q", output)
		}
	})

	t.Run("InspectInvalidObjectID", func(t *testing.T) {
		// Try to inspect a non-existent object ID
		output, ok := tc.sendCommand("/inspect #invalid-object-id-12345", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/inspect did not complete: %q", output)
		}
		// Should get an error, not valid JSON output
		if strings.Contains(output, `"ID":`) {
			t.Fatalf("/inspect should fail for invalid ID: %q", output)
		}
	})

	t.Run("JSSyntaxError", func(t *testing.T) {
		// Create a source file with JavaScript syntax errors
		badSourcePath := uniqueSourcePath("syntax_error")
		badSource := `setDescriptions([{
	Short: 'broken object',
	// Missing closing bracket and syntax error
	Long: 'This is broken
}]);
function unclosed( {
`
		if err := ts.WriteSource(badSourcePath, badSource); err != nil {
			t.Fatalf("failed to create %s: %v", badSourcePath, err)
		}
		// Clean up the bad source file when the test completes
		defer func() {
			if err := ts.RemoveSource(badSourcePath); err != nil {
				t.Logf("warning: failed to remove bad source file: %v", err)
			}
		}()

		// Try to create an object from the bad source
		// With proper JS syntax errors, /create should fail or show an error
		output, ok := tc.sendCommand("/create "+badSourcePath, defaultWaitTimeout)
		if !ok {
			t.Fatalf("/create did not complete: %q", output)
		}

		// Check the actual behavior:
		// 1. If /create reports an error (doesn't show "Created"), that's correct
		// 2. If /create shows "Created", the syntax error was deferred
		if !strings.Contains(output, "Created") {
			// Good - syntax error was caught during creation
			t.Logf("Syntax error correctly caught during /create: %q", output)
			return
		}

		// Object was created - extract ID and verify the broken state
		idMatch := regexp.MustCompile(`Created #(\S+)`).FindStringSubmatch(output)
		if len(idMatch) < 2 {
			t.Fatalf("could not extract object ID from: %q", output)
		}
		brokenID := idMatch[1]
		t.Logf("Object created with deferred syntax error: ID=%s", brokenID)

		// The object exists but has broken JS - verify /inspect still works
		inspectOutput, ok := tc.sendCommand("/inspect #"+brokenID, defaultWaitTimeout)
		if !ok {
			t.Fatalf("/inspect broken object did not complete: %q", inspectOutput)
		}
		// Should show the source path pointing to our bad source
		if !strings.Contains(inspectOutput, badSourcePath) {
			t.Fatalf("broken object should reference bad source path: %q", inspectOutput)
		}

		// Clean up the broken object
		tc.removeObject(t, brokenID, false)
	})

	t.Run("MoveInvalidObject", func(t *testing.T) {
		// Try to move a non-existent object
		output, ok := tc.sendCommand("/move #nonexistent-123 #genesis", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/move did not complete: %q", output)
		}
		// Should get an error
		if strings.Contains(output, "Moved") {
			t.Fatalf("/move should fail for invalid object: %q", output)
		}
	})

	t.Run("RemoveInvalidObject", func(t *testing.T) {
		// Try to remove a non-existent object
		output, ok := tc.sendCommand("/remove #nonexistent-456", defaultWaitTimeout)
		if !ok {
			t.Fatalf("/remove did not complete: %q", output)
		}
		// Should get an error
		if strings.Contains(output, "Removed") {
			t.Fatalf("/remove should fail for invalid object: %q", output)
		}
	})
}

// TestAuthenticationErrors tests authentication error handling.
// Note: The server loops on auth errors rather than returning errors,
// so we need to check the output messages and abort cleanly.
func TestAuthenticationErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ts := testServer

	t.Run("DuplicateUserCreation", func(t *testing.T) {
		// Create a unique user first
		username := fmt.Sprintf("duptest_%d", sourceCounter.Add(1))
		password := "testpass123"

		tc1, err := createUser(ts.SSHAddr(), username, password)
		if err != nil {
			t.Fatalf("first createUser: %v", err)
		}
		tc1.Close()

		// Start a new connection and try to create the same user
		tc2, err := newTerminalClient(ts.SSHAddr())
		if err != nil {
			t.Fatalf("newTerminalClient: %v", err)
		}
		defer tc2.Close()

		if _, ok := tc2.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("did not get initial prompt")
		}
		if err := tc2.sendLine("create user"); err != nil {
			t.Fatalf("sendLine create user: %v", err)
		}
		if _, ok := tc2.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("create user prompt did not appear")
		}
		// Send the duplicate username
		if err := tc2.sendLine(username); err != nil {
			t.Fatalf("sendLine username: %v", err)
		}

		// Should see "Username already exists!" and loop back for another username
		output, ok := tc2.waitForPrompt(defaultWaitTimeout)
		if !ok {
			t.Fatal("prompt after duplicate username did not appear")
		}
		if !strings.Contains(output, "Username already exists") {
			t.Errorf("expected 'Username already exists' error, got: %q", output)
		}

		// Abort to clean up
		if err := tc2.sendLine("abort"); err != nil {
			t.Fatalf("sendLine abort: %v", err)
		}
	})

	t.Run("InvalidPassword", func(t *testing.T) {
		// Create a user
		username := fmt.Sprintf("passtest_%d", sourceCounter.Add(1))
		password := "correctpass"

		tc1, err := createUser(ts.SSHAddr(), username, password)
		if err != nil {
			t.Fatalf("createUser: %v", err)
		}
		tc1.Close()

		// Start a new connection and try to login with wrong password
		tc2, err := newTerminalClient(ts.SSHAddr())
		if err != nil {
			t.Fatalf("newTerminalClient: %v", err)
		}
		defer tc2.Close()

		if _, ok := tc2.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("did not get initial prompt")
		}
		if err := tc2.sendLine("login user"); err != nil {
			t.Fatalf("sendLine login user: %v", err)
		}
		if _, ok := tc2.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("login user prompt did not appear")
		}
		// Send username
		if err := tc2.sendLine(username); err != nil {
			t.Fatalf("sendLine username: %v", err)
		}
		if _, ok := tc2.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("password prompt did not appear")
		}
		// Send wrong password
		if err := tc2.sendPassword("wrongpassword"); err != nil {
			t.Fatalf("sendLine wrong password: %v", err)
		}

		// Should see "Invalid credentials!" and loop back
		output, ok := tc2.waitForPrompt(defaultWaitTimeout)
		if !ok {
			t.Fatal("prompt after invalid password did not appear")
		}
		if !strings.Contains(output, "Invalid credentials") {
			t.Errorf("expected 'Invalid credentials' error, got: %q", output)
		}

		// Abort to clean up
		if err := tc2.sendLine("abort"); err != nil {
			t.Fatalf("sendLine abort: %v", err)
		}
	})

	t.Run("NonExistentUser", func(t *testing.T) {
		// Start a new connection and try to login as non-existent user
		tc, err := newTerminalClient(ts.SSHAddr())
		if err != nil {
			t.Fatalf("newTerminalClient: %v", err)
		}
		defer tc.Close()

		if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("did not get initial prompt")
		}
		if err := tc.sendLine("login user"); err != nil {
			t.Fatalf("sendLine login user: %v", err)
		}
		if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("login user prompt did not appear")
		}
		// Send non-existent username
		if err := tc.sendLine("nonexistent_user_xyz"); err != nil {
			t.Fatalf("sendLine username: %v", err)
		}
		if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
			t.Fatal("password prompt did not appear")
		}
		// Send any password
		if err := tc.sendPassword("anypassword"); err != nil {
			t.Fatalf("sendLine password: %v", err)
		}

		// Should see "Invalid credentials!" (same message as wrong password for security)
		output, ok := tc.waitForPrompt(defaultWaitTimeout)
		if !ok {
			t.Fatal("prompt after non-existent user did not appear")
		}
		if !strings.Contains(output, "Invalid credentials") {
			t.Errorf("expected 'Invalid credentials' error, got: %q", output)
		}

		// Abort to clean up
		if err := tc.sendLine("abort"); err != nil {
			t.Fatalf("sendLine abort: %v", err)
		}
	})
}

// TestMultipleSSHSessions tests that a user can have multiple concurrent SSH sessions.
func TestMultipleSSHSessions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ts := testServer

	// Create a test user
	username := fmt.Sprintf("multisession_%d", sourceCounter.Add(1))
	password := "testpass123"

	tc1, err := createUser(ts.SSHAddr(), username, password)
	if err != nil {
		t.Fatalf("createUser: %v", err)
	}
	defer tc1.Close()

	// Open a second session with the same user
	tc2, err := loginUser(ts.SSHAddr(), username, password)
	if err != nil {
		t.Fatalf("second login: %v", err)
	}
	defer tc2.Close()

	// Both sessions should be able to run commands
	// New users spawn in the universe root (Black cosmos)
	output1, ok := tc1.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatalf("session 1 look did not complete: %q", output1)
	}
	if !strings.Contains(output1, "cosmos") && !strings.Contains(output1, "Genesis") {
		t.Fatalf("session 1 should see spawn location: %q", output1)
	}

	output2, ok := tc2.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatalf("session 2 look did not complete: %q", output2)
	}
	if !strings.Contains(output2, "cosmos") && !strings.Contains(output2, "Genesis") {
		t.Fatalf("session 2 should see spawn location: %q", output2)
	}

	// Open a third session
	tc3, err := loginUser(ts.SSHAddr(), username, password)
	if err != nil {
		t.Fatalf("third login: %v", err)
	}
	defer tc3.Close()

	output3, ok := tc3.sendCommand("look", defaultWaitTimeout)
	if !ok {
		t.Fatalf("session 3 look did not complete: %q", output3)
	}
	if !strings.Contains(output3, "cosmos") && !strings.Contains(output3, "Genesis") {
		t.Fatalf("session 3 should see spawn location: %q", output3)
	}
}

// TestTransmitChallengesMovement tests that TransmitChallenges on exits filter who can perceive movement events.
// When an object moves in room A, observers in neighbouring room B (connected via exit with TransmitChallenges)
// should only see the movement if they pass the challenge check.
func TestTransmitChallengesMovement(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Create two connected rooms where the exit FROM A TO B has TransmitChallenges
	roomAPath := uniqueSourcePath("transmit_move_a")
	roomBPath := uniqueSourcePath("transmit_move_b")
	destPath := uniqueSourcePath("transmit_move_dest")

	// Create empty sources first
	if err := ts.WriteSource(roomAPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomAPath, err)
	}
	if err := ts.WriteSource(roomBPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", roomBPath, err)
	}
	if err := ts.WriteSource(destPath, ""); err != nil {
		t.Fatalf("failed to create %s: %v", destPath, err)
	}

	roomAID, err := tc.createObject(roomAPath)
	if err != nil {
		t.Fatalf("create room A: %v", err)
	}
	roomBID, err := tc.createObject(roomBPath)
	if err != nil {
		t.Fatalf("create room B: %v", err)
	}
	destID, err := tc.createObject(destPath)
	if err != nil {
		t.Fatalf("create dest room: %v", err)
	}

	// Room A has:
	// - exit to B with TransmitChallenges (perception 50) - events need skill to reach B
	// - exit to destination (where the object will move to)
	roomASource := fmt.Sprintf(`setDescriptions([{Short: 'Movement Source Room', Unique: true}]);
setExits([
	{Descriptions: [{Short: 'foggy window'}], Destination: '%s', TransmitChallenge: {Skills: {perception: true}, Level: 50}},
	{Descriptions: [{Short: 'exit'}], Destination: '%s'}
]);
`, roomBID, destID)
	if err := ts.WriteSource(roomAPath, roomASource); err != nil {
		t.Fatalf("failed to update %s: %v", roomAPath, err)
	}

	// Room B has a normal exit back to A (no TransmitChallenges)
	roomBSource := fmt.Sprintf(`setDescriptions([{Short: 'Observer Room', Unique: true}]);
setExits([{Descriptions: [{Short: 'clear window'}], Destination: '%s'}]);
`, roomAID)
	if err := ts.WriteSource(roomBPath, roomBSource); err != nil {
		t.Fatalf("failed to update %s: %v", roomBPath, err)
	}

	// Destination room exits back to A
	destSource := fmt.Sprintf(`setDescriptions([{Short: 'Destination Room', Unique: true}]);
setExits([{Descriptions: [{Short: 'back'}], Destination: '%s'}]);
`, roomAID)
	if err := ts.WriteSource(destPath, destSource); err != nil {
		t.Fatalf("failed to update %s: %v", destPath, err)
	}

	// Enter room A to create the moveable object
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Create a moveable object in room A
	moveablePath := uniqueSourcePath("transmit_moveable")
	moveableSource := `setDescriptions([{Short: 'glowing orb'}]);
setMovement({Active: true});
`
	if err := ts.WriteSource(moveablePath, moveableSource); err != nil {
		t.Fatalf("failed to create %s: %v", moveablePath, err)
	}
	moveableID, err := tc.createObject(moveablePath)
	if err != nil {
		t.Fatalf("create moveable: %v", err)
	}

	// Enter room B to create observers there
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomBID)); err != nil {
		t.Fatalf("/enter room B: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room B did not complete")
	}

	// Create a skilled observer in room B (perception 150 - passes the challenge)
	skilledObserverPath := uniqueSourcePath("skilled_move_observer")
	skilledObserverSource := `setDescriptions([{Short: 'skilled observer (watching)'}]);
setSkills({perception: {Practical: 150, Theoretical: 150}});
addCallback('movement', ['emit'], (msg) => {
	// Movement events have Object, Source, Destination (not source.exit like emit events)
	const desc = msg.Object ? msg.Object.Descriptions[0].Short : 'something';
	setDescriptions([{Short: 'skilled observer (saw: ' + desc + ')'}]);
});
`
	if err := ts.WriteSource(skilledObserverPath, skilledObserverSource); err != nil {
		t.Fatalf("failed to create %s: %v", skilledObserverPath, err)
	}
	if _, err := tc.createObject(skilledObserverPath); err != nil {
		t.Fatalf("create skilled observer: %v", err)
	}

	// Create an unskilled observer in room B (no perception - fails the challenge)
	unskilledObserverPath := uniqueSourcePath("unskilled_move_observer")
	unskilledObserverSource := `setDescriptions([{Short: 'unskilled observer (watching)'}]);
addCallback('movement', ['emit'], (msg) => {
	// Movement events have Object, Source, Destination (not source.exit like emit events)
	const desc = msg.Object ? msg.Object.Descriptions[0].Short : 'something';
	setDescriptions([{Short: 'unskilled observer (saw: ' + desc + ')'}]);
});
`
	if err := ts.WriteSource(unskilledObserverPath, unskilledObserverSource); err != nil {
		t.Fatalf("failed to create %s: %v", unskilledObserverPath, err)
	}
	if _, err := tc.createObject(unskilledObserverPath); err != nil {
		t.Fatalf("create unskilled observer: %v", err)
	}

	// The skilled observer also sees the unskilled one appear. Wait for that
	// event first: events due close together can run in either order, and it
	// would otherwise sometimes overwrite the description set by the move.
	if output, found := tc.waitForLookMatch("skilled observer (saw: unskilled observer (watching))", defaultWaitTimeout); !found {
		t.Fatalf("skilled observer should have seen the unskilled observer appear: %q", output)
	}

	// Move the object from room A to destination
	// Observers in room B should only see this if they pass the TransmitChallenges
	if err := tc.sendLine(fmt.Sprintf("/move #%s #%s", moveableID, destID)); err != nil {
		t.Fatalf("/move: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/move did not complete")
	}

	// Wait and verify: skilled observer should have seen the movement through the foggy window
	output, found := tc.waitForLookMatch("skilled observer (saw: glowing orb)", defaultWaitTimeout)
	if !found {
		t.Fatalf("skilled observer should have seen movement through the foggy window: %q", output)
	}

	// Unskilled observer should NOT have seen (still watching)
	if err := tc.sendLine("look"); err != nil {
		t.Fatalf("look: %v", err)
	}
	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatal("look did not complete")
	}
	if strings.Contains(output, "unskilled observer (saw:") {
		t.Fatalf("unskilled observer should NOT have seen movement through the foggy window (lacks perception skill): %q", output)
	}
	if !strings.Contains(output, "unskilled observer (watching)") {
		t.Fatalf("unskilled observer should still be watching: %q", output)
	}
}

// TestPrintFunction tests that the print() JS function outputs directly to the connection.
func TestPrintFunction(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Modify user.js to add a command that uses print()
	// Save original to restore later
	originalUserJS, err := ts.ReadSource("/user.js")
	if err != nil {
		t.Fatalf("failed to read user.js: %v", err)
	}

	// Add a testprint command to user.js
	newUserJS := originalUserJS + `
addCallback('testprint', ['command'], (msg) => {
	print('Hello, world!');
	print('This is a second line.');
	return true;
});
`
	if err := ts.WriteSource("/user.js", newUserJS); err != nil {
		t.Fatalf("failed to write user.js: %v", err)
	}
	defer func() {
		// Restore original user.js
		if err := ts.WriteSource("/user.js", originalUserJS); err != nil {
			t.Logf("warning: failed to restore user.js: %v", err)
		}
	}()

	// Execute the testprint command - should trigger print() output
	if err := tc.sendLine("testprint"); err != nil {
		t.Fatalf("testprint: %v", err)
	}

	// Wait for the printed output
	output := tc.readUntil(defaultWaitTimeout, func(s string) bool {
		return strings.Contains(s, "Hello, world!") && strings.Contains(s, "second line")
	})
	if !strings.Contains(output, "Hello, world!") {
		t.Fatalf("print() should output 'Hello, world!' to terminal, got: %q", output)
	}
	if !strings.Contains(output, "This is a second line.") {
		t.Fatalf("print() should output 'This is a second line.' to terminal, got: %q", output)
	}
}

// TestStatsUsersSummary tests the USERS section in /stats summary.
func TestStatsUsersSummary(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Run /stats and verify USERS section appears
	output, ok := tc.sendCommand("/stats", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/stats did not complete: %q", output)
	}

	// Check for USERS section with expected fields
	if !strings.Contains(output, "USERS") {
		t.Errorf("/stats should show USERS section: %q", output)
	}
	if !strings.Contains(output, "Total:") {
		t.Errorf("/stats USERS should show Total count: %q", output)
	}
	if !strings.Contains(output, "Wizards:") {
		t.Errorf("/stats USERS should show Wizards count: %q", output)
	}
	if !strings.Contains(output, "Owners:") {
		t.Errorf("/stats USERS should show Owners count: %q", output)
	}
	if !strings.Contains(output, "Online:") {
		t.Errorf("/stats USERS should show Online count: %q", output)
	}
}

// TestStatsUsersCommand tests the /stats users subcommand.
func TestStatsUsersCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Test basic /stats users command
	output, ok := tc.sendCommand("/stats users", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/stats users did not complete: %q", output)
	}

	// Check for table headers
	if !strings.Contains(output, "Name") {
		t.Errorf("/stats users should show Name column: %q", output)
	}
	if !strings.Contains(output, "Role") {
		t.Errorf("/stats users should show Role column: %q", output)
	}
	if !strings.Contains(output, "Last Login") {
		t.Errorf("/stats users should show Last Login column: %q", output)
	}

	// Check that the wizard user appears in the list
	if !strings.Contains(output, "testuser") {
		t.Errorf("/stats users should show testuser: %q", output)
	}

	// Test filtering by wizards
	output, ok = tc.sendCommand("/stats users wizards", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/stats users wizards did not complete: %q", output)
	}
	if !strings.Contains(output, "testuser") {
		t.Errorf("/stats users wizards should show testuser: %q", output)
	}

	// Test with limit
	output, ok = tc.sendCommand("/stats users name 5", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/stats users name 5 did not complete: %q", output)
	}
	// Just verify it completed successfully
	if strings.Contains(output, "Error") {
		t.Errorf("/stats users name 5 should not show error: %q", output)
	}
}

// TestLastLoginTracking tests that last login time is tracked.
func TestLastLoginTracking(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx := context.Background()

	// Create a new user for this test (username limited to 16 chars)
	username := fmt.Sprintf("login%d", time.Now().Unix()%100000)
	password := "testpass123"

	tc, err := createUser(testServer.SSHAddr(), username, password)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
	tc.Close()

	// Load the user and verify LastLogin is set (it's set on account creation)
	user, err := testServer.Storage().LoadUser(ctx, username)
	if err != nil {
		t.Fatalf("Failed to load user: %v", err)
	}
	if user.LastLogin().IsZero() {
		t.Errorf("LastLogin should be set after account creation")
	}
	firstLogin := user.LastLogin()

	// Wait for at least 1 second so Unix timestamp changes
	time.Sleep(1100 * time.Millisecond)
	tc, err = loginUser(testServer.SSHAddr(), username, password)
	if err != nil {
		t.Fatalf("Failed to login: %v", err)
	}
	tc.Close()

	// Verify LastLogin was updated
	user, err = testServer.Storage().LoadUser(ctx, username)
	if err != nil {
		t.Fatalf("Failed to load user after re-login: %v", err)
	}
	if !user.LastLogin().After(firstLogin) {
		t.Errorf("LastLogin should be updated after re-login: first=%v, second=%v", firstLogin, user.LastLogin())
	}
}

// TestTreeCommand tests the /tree wizard command for viewing object hierarchy.
func TestTreeCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Test basic /tree shows current location contents
	output, ok := tc.sendCommand("/tree", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/tree did not complete: %q", output)
	}
	// Should show object ID format (#id  name)
	if !strings.Contains(output, "#") {
		t.Errorf("/tree should show object IDs with #: %q", output)
	}

	// Test /tree on root object (empty ID)
	output, ok = tc.sendCommand("/tree #", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/tree # did not complete: %q", output)
	}
	// Root object should show genesis or similar top-level objects
	if !strings.Contains(output, "#") {
		t.Errorf("/tree # should show object IDs: %q", output)
	}

	// Test /tree with -r flag (target first, then flags)
	output, ok = tc.sendCommand("/tree # -r 2", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/tree # -r 2 did not complete: %q", output)
	}
	// Should show tree structure
	if !strings.Contains(output, "#") {
		t.Errorf("/tree # -r should show object IDs: %q", output)
	}
}

// TestLsTreeOutput tests the /ls command with tree-style output.
func TestLsTreeOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient

	// Test /ls on root directory shows tree-style output
	output, ok := tc.sendCommand("/ls /", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/ls / did not complete: %q", output)
	}
	// Tree output uses tree characters
	if !strings.Contains(output, "├──") && !strings.Contains(output, "└──") {
		t.Errorf("/ls / should use tree-style characters: %q", output)
	}
	// Should show item count
	if !strings.Contains(output, "items)") {
		t.Errorf("/ls / should show item count: %q", output)
	}

	// Test /ls with -r flag shows recursive output (path first, then flags)
	output, ok = tc.sendCommand("/ls / -r 2", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/ls / -r did not complete: %q", output)
	}
	// Should have tree indentation for subdirectories
	if !strings.Contains(output, "│") && !strings.Contains(output, "├──") {
		t.Errorf("/ls / -r should show nested tree structure: %q", output)
	}
}

// TestHandleMovementCallback tests that JS can intercept movement via handleMovement callback.
func TestHandleMovementCallback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	tc.ensureInGenesis(t)

	// Save original user.js to restore later
	originalUserJS, err := ts.ReadSource("/user.js")
	if err != nil {
		t.Fatalf("failed to read user.js: %v", err)
	}

	// Create two rooms with bidirectional exits
	roomAID, roomBID := createBidirectionalRooms(t, ts, tc, "handlemove", "Handle Room A", "Handle Room B", "east", "west")

	// Enter room A
	if err := tc.sendLine(fmt.Sprintf("/enter #%s", roomAID)); err != nil {
		t.Fatalf("/enter room A: %v", err)
	}
	if _, ok := tc.waitForPrompt(defaultWaitTimeout); !ok {
		t.Fatal("/enter room A did not complete")
	}

	// Verify we're in room A
	output, ok := tc.waitForLookMatch("Handle Room A", defaultWaitTimeout)
	if !ok {
		t.Fatalf("not in Handle Room A: %q", output)
	}

	// Test 1: Add handleMovement callback that BLOCKS movement
	blockingUserJS := originalUserJS + `
addCallback('handleMovement', ['emit'], (msg) => {
	print('Movement blocked by JS!');
	// Don't call moveObject - movement is blocked
	return true;
});
`
	if err := ts.WriteSource("/user.js", blockingUserJS); err != nil {
		t.Fatalf("failed to write blocking user.js: %v", err)
	}
	defer func() {
		if err := ts.WriteSource("/user.js", originalUserJS); err != nil {
			t.Logf("warning: failed to restore user.js: %v", err)
		}
	}()

	// Try to move east - should be blocked
	if err := tc.sendLine("east"); err != nil {
		t.Fatalf("east command: %v", err)
	}

	// Wait for the block message
	blockOutput := tc.readUntil(defaultWaitTimeout, func(s string) bool {
		return strings.Contains(s, "Movement blocked by JS!")
	})
	if !strings.Contains(blockOutput, "Movement blocked by JS!") {
		t.Fatalf("handleMovement callback should print block message, got: %q", blockOutput)
	}

	// Verify we're still in room A (movement was blocked)
	if !tc.waitForLocation("", roomAID, defaultWaitTimeout) {
		t.Fatal("user should still be in room A after blocked movement")
	}

	// Test 2: Change to handleMovement callback that ALLOWS movement
	allowingUserJS := originalUserJS + `
addCallback('handleMovement', ['emit'], (msg) => {
	print('Movement allowed by JS!');
	moveObject(getId(), msg.Exit.Destination);
	return true;
});
`
	if err := ts.WriteSource("/user.js", allowingUserJS); err != nil {
		t.Fatalf("failed to write allowing user.js: %v", err)
	}

	// Try to move east again - should work now
	if err := tc.sendLine("east"); err != nil {
		t.Fatalf("east command (allowed): %v", err)
	}

	// Wait for the allow message AND auto-look output (they come together)
	allowOutput := tc.readUntil(defaultWaitTimeout, func(s string) bool {
		return strings.Contains(s, "Movement allowed by JS!") && strings.Contains(s, "Handle Room B")
	})
	if !strings.Contains(allowOutput, "Movement allowed by JS!") {
		t.Fatalf("handleMovement callback should print allow message, got: %q", allowOutput)
	}
	if !strings.Contains(allowOutput, "Handle Room B") {
		t.Fatalf("auto-look should show Handle Room B after movement, got: %q", allowOutput)
	}

	// Verify we moved to room B
	if !tc.waitForLocation("", roomBID, defaultWaitTimeout) {
		t.Fatal("user should be in room B after allowed movement")
	}
}

// TestWizCommandsChangeNamedTargets tests that /setstate and /skills change the
// real object when the target is given by name rather than by #id.
func TestWizCommandsChangeNamedTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	tc.ensureInGenesis(t)

	sourcePath := uniqueSourcePath("named_target")
	if err := testServer.WriteSource(sourcePath, `setDescriptions([{Short: 'zorkwidget'}]);`); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	objID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create zorkwidget: %v", err)
	}

	if output, ok := tc.sendCommand("/setstate zorkwidget Foo 7", defaultWaitTimeout); !ok || !strings.Contains(output, "OK") {
		t.Fatalf("/setstate by name failed: %q", output)
	}
	output, ok := tc.sendCommand(fmt.Sprintf("/inspect #%s State", objID), defaultWaitTimeout)
	if !ok || !strings.Contains(output, "Foo") {
		t.Fatalf("/setstate by name should change the object's state: %q", output)
	}

	if output, ok := tc.sendCommand("/skills zorkwidget climbing 10 5", defaultWaitTimeout); !ok || !strings.Contains(output, "Set climbing") {
		t.Fatalf("/skills by name failed: %q", output)
	}
	output, ok = tc.sendCommand(fmt.Sprintf("/skills #%s", objID), defaultWaitTimeout)
	if !ok || !strings.Contains(output, "climbing") {
		t.Fatalf("/skills by name should change the object's skills: %q", output)
	}
}

// TestClearIntervalTwice tests that clearing an already cleared interval is not an error.
func TestClearIntervalTwice(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	tc.ensureInGenesis(t)

	sourcePath := uniqueSourcePath("clear_twice")
	source := `addCallback('created', ['emit'], (msg) => {
	state.timer = setInterval(60000, 'tick', {});
	setDescriptions([{Short: 'twiceclock (running)'}]);
});
addCallback('stop', ['emit'], (msg) => {
	clearInterval(state.timer);
	clearInterval(state.timer);
	setDescriptions([{Short: 'twiceclock (stopped)'}]);
});
`
	if err := testServer.WriteSource(sourcePath, source); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	objID, err := tc.createObject(sourcePath)
	if err != nil {
		t.Fatalf("create twiceclock: %v", err)
	}

	if output, ok := tc.sendCommand(fmt.Sprintf("/emit #%s stop emit {}", objID), defaultWaitTimeout); !ok {
		t.Fatalf("/emit stop did not complete: %q", output)
	}
	if output, found := tc.waitForLookMatch("twiceclock (stopped)", defaultWaitTimeout); !found {
		t.Fatalf("clearing an interval twice should not fail the callback: %q", output)
	}
}

// TestMovementEventSentOnce tests that an observer who perceives both ends of
// a move gets one movement event, not one per end.
func TestMovementEventSentOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer
	tc.ensureInGenesis(t)

	watcherPath := uniqueSourcePath("once_watcher")
	watcherSource := `setDescriptions([{Short: 'oncewatcher'}]);
addCallback('movement', ['emit'], (msg) => {
	if (msg.Object.Descriptions[0].Short === 'oncemover') {
		state.seen = (state.seen || 0) + 1;
	}
});
addCallback('done', ['emit'], (msg) => {
	setDescriptions([{Short: 'oncewatcher (final ' + state.seen + ')'}]);
});
`
	if err := ts.WriteSource(watcherPath, watcherSource); err != nil {
		t.Fatalf("failed to create %s: %v", watcherPath, err)
	}
	watcherID, err := tc.createObject(watcherPath)
	if err != nil {
		t.Fatalf("create watcher: %v", err)
	}

	// A side room whose exit leads back to genesis, so the watcher in genesis
	// perceives things both leaving genesis and arriving in the side room.
	roomPath := uniqueSourcePath("once_room")
	roomSource := `setDescriptions([{Short: 'onceroom'}]);
setExits([{Descriptions: [{Short: 'out'}], Destination: 'genesis'}]);
`
	if err := ts.WriteSource(roomPath, roomSource); err != nil {
		t.Fatalf("failed to create %s: %v", roomPath, err)
	}
	roomID, err := tc.createObject(roomPath)
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	moverPath := uniqueSourcePath("once_mover")
	if err := ts.WriteSource(moverPath, `setDescriptions([{Short: 'oncemover'}]);`); err != nil {
		t.Fatalf("failed to create %s: %v", moverPath, err)
	}
	moverID, err := tc.createObject(moverPath)
	if err != nil {
		t.Fatalf("create mover: %v", err)
	}

	// Appearing is one movement, the move into the side room should be one more.
	seen := func(n int) bool {
		return waitForCondition(defaultWaitTimeout, 50*time.Millisecond, func() bool {
			output, ok := tc.sendCommand(fmt.Sprintf("/inspect #%s State", watcherID), defaultWaitTimeout)
			return ok && strings.Contains(output, fmt.Sprintf(`seen\":%d`, n))
		})
	}
	if !seen(1) {
		t.Fatal("watcher never saw the mover appear")
	}
	if output, ok := tc.sendCommand(fmt.Sprintf("/move #%s #%s", moverID, roomID), defaultWaitTimeout); !ok {
		t.Fatalf("/move did not complete: %q", output)
	}
	if !seen(2) {
		t.Fatal("watcher never saw the move")
	}

	// A duplicate would be queued for the same instant as the event just seen,
	// so it runs before this later event reports the final count.
	if output, ok := tc.sendCommand(fmt.Sprintf("/emit #%s done emit {}", watcherID), defaultWaitTimeout); !ok {
		t.Fatalf("/emit done did not complete: %q", output)
	}
	if output, found := tc.waitForLookMatch("oncewatcher (final 2)", defaultWaitTimeout); !found {
		t.Fatalf("watcher should have seen exactly two movements: %q", output)
	}
}

// TestCommandGoesToNamedObject tests that a command naming an object is
// handled by that object, when several objects handle the same command.
func TestCommandGoesToNamedObject(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	if _, err := tc.enterIsolatedRoom(ts, "namedTarget"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	for _, colour := range []string{"red", "blue", "green"} {
		path := uniqueSourcePath(colour + "_gate")
		source := fmt.Sprintf(`setDescriptions([{Short: '%[1]s gate (shut)'}]);
addCallback('unlatch', ['action'], (msg) => {
	setDescriptions([{Short: '%[1]s gate (open)'}]);
});
`, colour)
		if err := ts.WriteSource(path, source); err != nil {
			t.Fatalf("failed to create %s: %v", path, err)
		}
		if _, err := tc.createObject(path); err != nil {
			t.Fatalf("create %s gate: %v", colour, err)
		}
	}

	// Without routing by name, a random gate would handle each command.
	for _, colour := range []string{"blue", "green"} {
		if output, ok := tc.sendCommand("unlatch "+colour, defaultWaitTimeout); !ok {
			t.Fatalf("unlatch %s did not complete: %q", colour, output)
		}
	}
	output, found := tc.waitForLookMatchFunc(func(s string) bool {
		return strings.Contains(s, "blue gate (open)") && strings.Contains(s, "green gate (open)")
	}, defaultWaitTimeout)
	if !found {
		t.Fatalf("the named gates should be open: %q", output)
	}
	if !strings.Contains(output, "red gate (shut)") {
		t.Fatalf("the gate that was not named should still be shut: %q", output)
	}
}

// TestSetSpawnTakesEffectAtOnce tests that changing the spawn location with
// /setstate decides where the next new user appears, without a restart.
func TestSetSpawnTakesEffectAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	roomID, err := tc.enterIsolatedRoom(ts, "spawnRoom")
	if err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}
	roomID = strings.TrimPrefix(roomID, "#")

	setSpawn := func(id string) {
		t.Helper()
		output, ok := tc.sendCommand("/setstate # Spawn.Container "+id, defaultWaitTimeout)
		if !ok || !strings.Contains(output, "OK") {
			t.Fatalf("/setstate Spawn.Container %q failed: %q", id, output)
		}
	}
	setSpawn(roomID)
	defer setSpawn("genesis")

	newcomer, err := createUser(ts.SSHAddr(), "spawnnewcomer", "newcomerpass123")
	if err != nil {
		t.Fatalf("createUser: %v", err)
	}
	defer newcomer.Close()

	output, found := tc.waitForLookMatch("spawnnewcomer", defaultWaitTimeout)
	if !found {
		t.Fatalf("the new user should have appeared in the spawn room: %q", output)
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// TestWaitForPromptIgnoresNotificationPrompt tests that the prompt redrawn after
// an asynchronous notification isn't taken for the end of a command's response.
func TestWaitForPromptIgnoresNotificationPrompt(t *testing.T) {
	tc := &terminalClient{
		stdin:  nopWriteCloser{io.Discard},
		readCh: make(chan readResult, 2),
	}
	if err := tc.sendLine("/addwiz bob"); err != nil {
		t.Fatal(err)
	}
	tc.readCh <- readResult{data: []byte("\x1b[2D\x1b[KA tiny item appears.\r\n> ")}
	tc.readCh <- readResult{data: []byte("/addwiz bob\r\nGranted\r\n> ")}

	output, ok := tc.waitForPrompt(defaultWaitTimeout)
	if !ok {
		t.Fatalf("no prompt found: %q", output)
	}
	if !strings.Contains(output, "Granted") {
		t.Fatalf("should wait for the command's own prompt: %q", output)
	}
}

// TestSetterTakesValueWithToJSON tests that a setter reads what it is
// given before it takes the object: a toJSON that reads the same object
// would otherwise wait for it forever. It also tests that a setter
// replaces what was there and keeps none of it.
func TestSetterTakesValueWithToJSON(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	if _, err := tc.enterIsolatedRoom(ts, "setterToJSON"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	sourcePath := uniqueSourcePath("setter_tojson")
	source := `setDescriptions([{Short: 'brass lamp', Long: 'It is lit.'}]);
setDescriptions([{toJSON() { return {Short: getDescriptions()[0].Short + ' (seen)'}; }}]);
`
	if err := ts.WriteSource(sourcePath, source); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, found := tc.waitForObject("*brass lamp (seen)*", defaultWaitTimeout); !found {
		t.Fatal("the setter did not take a value whose toJSON reads the object")
	}
	output, ok := tc.sendCommand("/inspect '*brass lamp (seen)*'", defaultWaitTimeout)
	if !ok {
		t.Fatalf("/inspect did not complete: %q", output)
	}
	if strings.Contains(output, "It is lit.") {
		t.Fatalf("the setter kept part of the old value: %q", output)
	}
}

// TestSetterRefusesValueWithToString tests that a setter that refuses
// what it is given does not read it while it holds the object: the
// value's toString may read the same object.
func TestSetterRefusesValueWithToString(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	if _, err := tc.enterIsolatedRoom(ts, "setterToString"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	sourcePath := uniqueSourcePath("setter_tostring")
	source := `setDescriptions([{Short: 'iron lamp'}]);
try {
	setDescriptions({toString() { return getDescriptions()[0].Short; }});
} catch (e) {
	setDescriptions([{Short: 'iron lamp (refused)'}]);
}
`
	if err := ts.WriteSource(sourcePath, source); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, found := tc.waitForObject("*iron lamp (refused)*", defaultWaitTimeout); !found {
		t.Fatal("the setter did not refuse a value that is not a list and go on")
	}
}

// TestSetterRefusesNull tests that a setter refuses null, and what
// cannot be written as JSON and read back, and keeps the old value: taken, null would
// empty the value, and an object with no source path never runs again.
func TestSetterRefusesNull(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	tc := wizardClient
	ts := testServer

	if _, err := tc.enterIsolatedRoom(ts, "setterNull"); err != nil {
		t.Fatalf("failed to enter isolated room: %v", err)
	}

	sourcePath := uniqueSourcePath("setter_null")
	source := `setSkills({ringing: {Practical: 10}});
setMovement({Active: true, Verb: 'sways'});
const loop = {};
loop.self = loop;
let refused = 0;
const refuse = (set, value) => { try { set(value); } catch (e) { refused++; } };
for (const set of [setSourcePath, setSkills, setMovement, setLearning, setDescriptions]) {
	refuse(set, null);
}
refuse(setSkills, undefined);
refuse(setSkills, NaN);
refuse(setSkills, loop);
refuse(setSkills, {toJSON() { throw new Error('no'); }});
refuse(setSkills, {ringing: {Practical: 1e39}});
const kept = getSourcePath() && getSkills().ringing.Practical == 10 && getMovement().Verb == 'sways';
setDescriptions([{Short: 'brass bell (' + refused + ' refused, ' + (kept ? 'kept' : 'lost') + ')'}]);
`
	if err := ts.WriteSource(sourcePath, source); err != nil {
		t.Fatalf("failed to create %s: %v", sourcePath, err)
	}
	if _, err := tc.createObject(sourcePath); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, found := tc.waitForObject("*brass bell (10 refused, kept)*", defaultWaitTimeout); !found {
		output, _ := tc.waitForObject("*brass bell*", defaultWaitTimeout)
		t.Fatalf("setters should refuse null and what is not JSON, and keep the old value: %q", output)
	}
}
