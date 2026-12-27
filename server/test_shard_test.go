package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// testShardEnv splits the package's tests over several runs: "2/3" runs the
// second of three parts (CI's Windows jobs). Unset, every test runs.
const testShardEnv = "TERMOTE_TEST_SHARD"

// applyTestShard limits this run to the tests of its shard. The names come
// from the binary itself, so a new test is always in exactly one shard, and
// -run is set here rather than on the command line, which Windows limits to
// 32,767 characters.
func applyTestShard() error {
	spec := os.Getenv(testShardEnv)
	if spec == "" {
		return nil
	}
	shard, total, err := parseTestShard(spec)
	if err != nil {
		return err
	}
	// The tests start this binary again as their helpers.
	os.Unsetenv(testShardEnv)
	flag.Parse()
	if flag.Lookup("test.list").Value.String() != "" {
		return nil
	}
	if flag.Lookup("test.run").Value.String() != "" {
		return errors.New(testShardEnv + " cannot be used with -run")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	out, err := exec.Command(self, "-test.list=^(Test|Example|Fuzz)").Output()
	if err != nil {
		return fmt.Errorf("list the tests: %w", err)
	}
	all := strings.Fields(string(out))
	names := testsOfShard(all, shard, total)
	if len(names) == 0 {
		return fmt.Errorf("shard %s has no tests", spec)
	}
	fmt.Printf("shard %s: %d of %d tests\n", spec, len(names), len(all))
	return flag.Set("test.run", testShardPattern(names))
}

func parseTestShard(spec string) (shard, total int, err error) {
	a, b, _ := strings.Cut(spec, "/")
	shard, err1 := strconv.Atoi(a)
	total, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || shard < 1 || shard > total {
		return 0, 0, fmt.Errorf("%s=%q: want <shard>/<total>, such as 1/3", testShardEnv, spec)
	}
	return shard, total, nil
}

// testsOfShard deals the tests out in turn: those of one file, which tend to
// take about as long as each other, spread over every shard.
func testsOfShard(all []string, shard, total int) []string {
	var names []string
	for i := shard - 1; i < len(all); i += total {
		names = append(names, all[i])
	}
	return names
}

func testShardPattern(names []string) string {
	return "^(" + strings.Join(names, "|") + ")$"
}

func TestShardsRunEachTestOnce(t *testing.T) {
	// TestA is a prefix of the others: a shard must not run it for them.
	all := []string{"TestA", "TestAB", "TestABC", "TestB", "ExampleA", "FuzzA", "TestC"}
	for total := 1; total <= len(all); total++ {
		runs := map[string]int{}
		for shard := 1; shard <= total; shard++ {
			re := regexp.MustCompile(testShardPattern(testsOfShard(all, shard, total)))
			for _, name := range all {
				if re.MatchString(name) {
					runs[name]++
				}
			}
		}
		for _, name := range all {
			if runs[name] != 1 {
				t.Errorf("%d shards run %s %d times", total, name, runs[name])
			}
		}
	}
}

func TestParseTestShard(t *testing.T) {
	if shard, total, err := parseTestShard("2/3"); shard != 2 || total != 3 || err != nil {
		t.Errorf("2/3 = %d, %d, %v", shard, total, err)
	}
	bad := []string{"1", "0/3", "4/3", "-1/3", "1/0", "a/3", "1/b", "1/3/3", "/"}
	for _, spec := range bad {
		if _, _, err := parseTestShard(spec); err == nil {
			t.Errorf("%q was accepted", spec)
		}
	}
}
