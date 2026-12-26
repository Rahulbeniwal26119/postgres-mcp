package main

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	minPassing      = 16
	evalConcurrency = 5
)

var evalQuestions = []struct {
	question string
	want     []string
}{
	{"How many films are in the catalog?", []string{"1000"}},
	{"How many rentals have not been returned yet?", []string{"241"}},
	{"Which film category brings in the most revenue?", []string{"action"}},
	{"Which actor appears in the most films?", []string{"gina degeneres"}},
	{"What is the most rented film?", []string{"cat coneheads"}},
	{"How many films are rated PG-13?", []string{"223"}},
	{"What is the average rental rate of a film, to the cent?", []string{"2.98"}},
	{"Which month had the most rentals?", []string{"july", "2022"}},
	{"How many customers are active?", []string{"966"}},
	{"What is the ID of the customer who has spent the most in total?", []string{"526"}},
	{"How many films have no copies in the inventory?", []string{"42"}},
	{"How many films run longer than 180 minutes?", []string{"39"}},
	{"Which country has the most customers, and how many customers are there?", []string{"mexico", "430"}},
	{"What was the total amount of all payments made in 2023, to the cent?", []string{"26292.31"}},
	{"Which film category has the longest average film length, and what is that average to two decimal places?", []string{"music", "120.49"}},
	{"How many films include deleted scenes as a special feature?", []string{"503"}},
	{"A rental is late when the time from rental to return is longer than the film's rental duration in days. How many returned rentals were late?", []string{"27750"}},
	{"What is the full name of the customer who has made the most rentals?", []string{"russell brinson"}},
	{"How many customers have made more than 50 rentals?", []string{"608"}},
	{"Which full name is shared by more than one actor?", []string{"susan davis"}},
}

func TestEval(t *testing.T) {
	if os.Getenv("ANALYST_EVAL") == "" {
		t.Skip("calls the model API, which costs money; set ANALYST_EVAL=1 to run it")
	}
	bin := filepath.Join(t.TempDir(), "safedb-mcp")
	if out, err := exec.Command("go", "build", "-o", bin, "../safedb-mcp").CombinedOutput(); err != nil {
		t.Fatalf("build safedb-mcp: %v\n%s", err, out)
	}
	session, err := connectMCP(t.Context(), bin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	tools, err := mcpTools(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	provider, model := os.Getenv("ANALYST_PROVIDER"), os.Getenv("ANALYST_MODEL")
	t.Logf("provider %s, model %s", cmp.Or(provider, "claude"), cmp.Or(model, defaultClaudeModel))

	type result struct {
		answer answer
		err    error
	}
	results := make([]result, len(evalQuestions))
	slots := make(chan struct{}, evalConcurrency)
	var wg sync.WaitGroup
	for i, q := range evalQuestions {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i].answer, results[i].err = answerQuestion(t.Context(), provider, model, q.question, tools)
		})
	}
	wg.Wait()

	passed := 0
	var total usage
	for i, q := range evalQuestions {
		a, err := results[i].answer, results[i].err
		total.input += a.usage.input
		total.output += a.usage.output
		verdict := "FAIL"
		if err == nil && containsAll(a.text, q.want) {
			passed++
			verdict = "pass"
		}
		t.Logf("%s  %s\n      want %q, %d in %d out, error: %v\n      answer: %s",
			verdict, q.question, q.want, a.usage.input, a.usage.output, err, strings.Join(strings.Fields(a.text), " "))
	}
	t.Logf("%d/%d passed, %d input and %d output tokens in total", passed, len(evalQuestions), total.input, total.output)
	if passed < minPassing {
		t.Errorf("%d/%d passed, want at least %d", passed, len(evalQuestions), minPassing)
	}
}

func containsAll(answer string, want []string) bool {
	answer = strings.ToLower(strings.ReplaceAll(answer, ",", ""))
	for _, w := range want {
		if !strings.Contains(answer, w) {
			return false
		}
	}
	return true
}
