package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var required = []string{"UT01", "UT02", "UT03", "API01", "API02", "API03", "DB01", "DB02", "UI01", "UI02"}

var smokeRun = `^(TestUT02_discountBoundary|TestAPI03_anotherUserCannotRead|TestUI01_createAndCancelInBrowser)$`

var idPattern = regexp.MustCompile(`(UT0[1-3]|API0[1-3]|DB0[12]|UI0[12])_`)

func main() {
	mode := "full"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "preflight", "full", "smoke", "failure":
	default:
		fmt.Fprintln(os.Stderr, "Режим: preflight | full | smoke | failure")
		os.Exit(2)
	}

	root, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		fatal(fmt.Errorf("запускайте из каталога shop: %w", err))
	}

	artifact := filepath.Join(root, "artifacts", fmt.Sprintf("%s_%d", mode, time.Now().UnixMilli()))
	if err := os.MkdirAll(artifact, 0o755); err != nil {
		fatal(err)
	}
	fmt.Printf("Режим %s. Логи: %s\n", mode, artifact)

	args := []string{"test", "-json", "-count=1", "-p", "1", "-timeout", "20m"}
	switch mode {
	case "preflight":
		args = append(args, "./tests/env")
	case "smoke":
		args = append(args, "-run", smokeRun, "./...")
	default:
		args = append(args, "./...")
	}

	start := time.Now()
	goExit := runGo(root, artifact, args, mode == "failure")
	seconds := time.Since(start).Seconds()

	events, err := os.ReadFile(filepath.Join(artifact, "test-events.json"))
	if err != nil && !os.IsNotExist(err) {
		fatal(err)
	}
	recs := parseEvents(events)
	tests, passed, failed, skipped := 0, 0, 0, 0
	ids := map[string]bool{}
	var failedNames []string
	for _, rec := range recs {
		tests++
		switch rec.status {
		case "pass":
			passed++
		case "skip":
			skipped++
		default:
			failed++
			failedNames = append(failedNames, rec.name)
		}
		if m := idPattern.FindStringSubmatch(rec.name); m != nil {
			ids[m[1]] = true
		}
	}
	sort.Strings(failedNames)
	expect := required
	if mode == "smoke" {
		expect = []string{"UT02", "API03", "UI01"}
	}
	if mode == "preflight" {
		expect = nil
	}
	var missing []string
	for _, id := range expect {
		if !ids[id] {
			missing = append(missing, id)
		}
	}
	idList := keys(ids)

	gate := tests > 0 && skipped == 0 && failed == 0
	if mode == "full" || mode == "failure" {
		gate = gate && len(missing) == 0
	}
	if mode == "smoke" {
		gate = gate && len(idList) == 3 && ids["UT02"] && ids["API03"] && ids["UI01"]
	}

	resultsDir := filepath.Join(artifact, "allure-results")
	writeAllure(resultsDir, recs)
	allureExit := runAllure(resultsDir, filepath.Join(artifact, "allure-report"), filepath.Join(artifact, "allure.log"))
	writeJUnit(filepath.Join(artifact, "junit.xml"), recs, seconds)
	if junit, err := os.ReadFile(filepath.Join(artifact, "junit.xml")); err == nil {
		_ = os.WriteFile(filepath.Join(root, "artifacts", "junit.xml"), junit, 0o644)
	}

	exit := 0
	if goExit != 0 {
		exit = goExit
	} else if !gate {
		exit = 6
	} else if allureExit != 0 {
		exit = allureExit
	}
	summary := fmt.Sprintf("mode=%s\nexit=%d\ngo_exit=%d\nallure_exit=%d\ntests=%d\npassed=%d\nfailed=%d\nskipped=%d\nseconds=%.3f\nscenario_ids=%s\nmissing_ids=%s\nfailed_tests=%s\n",
		mode, exit, goExit, allureExit, tests, passed, failed, skipped, seconds, strings.Join(idList, ","), strings.Join(missing, ","), strings.Join(failedNames, ","))
	if err := os.WriteFile(filepath.Join(artifact, "summary.properties"), []byte(summary), 0o644); err != nil {
		fatal(err)
	}
	fmt.Print(summary)
	if mode == "preflight" {
		fmt.Println("Preflight проверяет только среду. Он НЕ означает, что итоговая работа выполнена.")
	}
	if exit != 0 {
		fmt.Fprintln(os.Stderr, "Проверка НЕ пройдена. При контролируемом падении это ожидается. Смотрите сохранённые логи.")
	}
	os.Exit(exit)
}

type record struct {
	pkg     string
	name    string
	start   time.Time
	elapsed float64
	status  string
	output  strings.Builder
}

func runGo(root, artifact string, args []string, demoFail bool) int {
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	env := make([]string, 0, len(os.Environ()))
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "DEMO_FAIL=") {
			continue
		}
		env = append(env, e)
	}
	if demoFail {
		env = append(env, "DEMO_FAIL=true")
	}
	cmd.Env = env
	raw, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(artifact, "test-events.json"), raw, 0o644)
	_ = os.WriteFile(filepath.Join(artifact, "go.log"), raw, 0o644)
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

type testEvent struct {
	Time    time.Time `json:"Time"`
	Action  string    `json:"Action"`
	Package string    `json:"Package"`
	Test    string    `json:"Test"`
	Elapsed float64   `json:"Elapsed"`
	Output  string    `json:"Output"`
}

func parseEvents(raw []byte) []*record {
	order := []string{}
	byKey := map[string]*record{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] != '{' {
			continue
		}
		var ev testEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.Test == "" {
			continue
		}
		name := ev.Test
		if i := strings.IndexByte(name, '/'); i >= 0 {
			name = name[:i]
		}
		key := ev.Package + "/" + name
		rec := byKey[key]
		if ev.Action == "run" && !strings.Contains(ev.Test, "/") {
			rec = &record{pkg: ev.Package, name: name, start: ev.Time, status: "failed"}
			byKey[key] = rec
			order = append(order, key)
			continue
		}
		if rec == nil {
			continue
		}
		if ev.Action == "output" {
			rec.output.WriteString(ev.Output)
		}
		if !strings.Contains(ev.Test, "/") && (ev.Action == "pass" || ev.Action == "fail" || ev.Action == "skip") {
			rec.status = ev.Action
			rec.elapsed = ev.Elapsed
			if rec.start.IsZero() {
				rec.start = ev.Time.Add(-time.Duration(ev.Elapsed * float64(time.Second)))
			}
		}
	}
	out := make([]*record, 0, len(order))
	seen := map[string]bool{}
	for _, key := range order {
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, byKey[key])
	}
	return out
}

func writeAllure(dir string, recs []*record) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "environment.properties"), []byte("language=go\nframework=go test\ndb=sqlite\napp=1.0.0\n"), 0o644)
	for _, rec := range recs {
		status := map[string]string{"pass": "passed", "fail": "failed", "skip": "skipped"}[rec.status]
		if status == "" {
			status = "broken"
		}
		start := rec.start
		if start.IsZero() {
			start = time.Now()
		}
		stop := start.Add(time.Duration(rec.elapsed * float64(time.Second)))
		id := ""
		if m := idPattern.FindStringSubmatch(rec.name); m != nil {
			id = m[1]
		}
		labels := []map[string]string{
			{"name": "language", "value": "go"},
			{"name": "framework", "value": "go test"},
			{"name": "package", "value": rec.pkg},
			{"name": "tag", "value": tagOf(rec.name, id)},
		}
		if id == "UT02" || id == "API03" || id == "UI01" {
			labels = append(labels, map[string]string{"name": "tag", "value": "smoke"})
		}
		body := map[string]any{
			"uuid":      fmt.Sprintf("%s-%d", sanitize(rec.name), start.UnixNano()),
			"historyId": rec.pkg + "." + rec.name,
			"name":      rec.name,
			"fullName":  rec.pkg + "." + rec.name,
			"status":    status,
			"stage":     "finished",
			"start":     start.UnixMilli(),
			"stop":      stop.UnixMilli(),
			"labels":    labels,
		}
		if status == "failed" || status == "broken" {
			msg := strings.TrimSpace(rec.output.String())
			if len(msg) > 4000 {
				msg = msg[len(msg)-4000:]
			}
			body["statusDetails"] = map[string]string{"message": msg, "trace": msg}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			continue
		}
		_ = os.WriteFile(filepath.Join(dir, body["uuid"].(string)+"-result.json"), raw, 0o644)
	}
}

func tagOf(name, id string) string {
	switch {
	case strings.HasPrefix(id, "UT"):
		return "unit"
	case strings.HasPrefix(id, "API"):
		return "api"
	case strings.HasPrefix(id, "DB"):
		return "db"
	case strings.HasPrefix(id, "UI"):
		return "ui"
	case strings.HasPrefix(name, "TestEnv"):
		return "infra"
	default:
		return "extra"
	}
}

func writeJUnit(path string, recs []*record, seconds float64) {
	var b strings.Builder
	failed := 0
	skipped := 0
	for _, rec := range recs {
		if rec.status == "fail" || rec.status == "" {
			failed++
		}
		if rec.status == "skip" {
			skipped++
		}
	}
	fmt.Fprintf(&b, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<testsuite name=\"itmo-shop\" tests=\"%d\" failures=\"%d\" skipped=\"%d\" time=\"%.3f\">\n",
		len(recs), failed, skipped, seconds)
	for _, rec := range recs {
		fmt.Fprintf(&b, "  <testcase classname=\"%s\" name=\"%s\" time=\"%.3f\">", xml(rec.pkg), xml(rec.name), rec.elapsed)
		switch rec.status {
		case "fail", "":
			msg := strings.TrimSpace(rec.output.String())
			if len(msg) > 4000 {
				msg = msg[len(msg)-4000:]
			}
			fmt.Fprintf(&b, "<failure message=\"failed\"><![CDATA[%s]]></failure>", strings.ReplaceAll(msg, "]]>", "]] >"))
		case "skip":
			b.WriteString("<skipped></skipped>")
		}
		b.WriteString("</testcase>\n")
	}
	b.WriteString("</testsuite>\n")
	_ = os.WriteFile(path, []byte(b.String()), 0o644)
}

func runAllure(results, out, logPath string) int {
	allure, err := exec.LookPath("allure")
	if err != nil {
		_ = os.WriteFile(logPath, []byte("allure CLI не найден в PATH\n"), 0o644)
		return 1
	}
	cmd := exec.Command(allure, "generate", results, "-o", out, "--clean")
	raw, err := cmd.CombinedOutput()
	_ = os.WriteFile(logPath, raw, 0o644)
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	return 1
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ' ' {
			return '-'
		}
		return r
	}, s)
}

func xml(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
