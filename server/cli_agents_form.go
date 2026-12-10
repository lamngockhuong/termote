package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A form (several questions of a Claude Code AskUserQuestion held for its
// hook, or an OpenCode question) from `termote agents answer`: one answer
// per question, in order, each an option's number, several numbers for a
// multi-select question ("1,3"), or "-" to leave an optional one out;
// `--field <n>=<text>` gives question n a typed answer instead.

// formAnswerRe is one positional answer to a form.
var formAnswerRe = regexp.MustCompile(`^(?:[0-9]+(?:,[0-9]+)*|-)$`)

// formFieldArg is one --field <n>=<text>.
type formFieldArg struct {
	n    int
	text string
}

func parseFormField(s string) (formFieldArg, error) {
	k, v, ok := strings.Cut(s, "=")
	n, err := strconv.Atoi(k)
	if !ok || err != nil || n < 1 {
		return formFieldArg{}, fmt.Errorf("--field is <question number>=<answer>")
	}
	return formFieldArg{n: n, text: v}, nil
}

// formChoice builds the choice the answer route takes for form p from the
// positional answers and the --field ones, or a usage error naming the
// question at fault.
func formChoice(p AgentPrompt, answers []string, fields []formFieldArg) (any, error) {
	if len(answers) > len(p.Fields) {
		return nil, usageError("the form has %d questions; %d answers were given", len(p.Fields), len(answers))
	}
	out := map[string]any{}
	given := make([]bool, len(p.Fields))
	for i, a := range answers {
		f := p.Fields[i]
		given[i] = true
		if a == "-" {
			continue
		}
		v, err := formNumbers(f, a)
		if err != nil {
			return nil, usageError("question %d (%s): %v", i+1, plainText(f.Title), err)
		}
		out[f.Key] = v
	}
	for _, fa := range fields {
		if fa.n > len(p.Fields) {
			return nil, usageError("--field %d: the form has %d questions", fa.n, len(p.Fields))
		}
		f := p.Fields[fa.n-1]
		if given[fa.n-1] && answers[fa.n-1] != "-" {
			return nil, usageError("question %d (%s) is answered twice", fa.n, plainText(f.Title))
		}
		given[fa.n-1] = true
		v, err := formText(f, fa.text)
		if err != nil {
			return nil, usageError("question %d (%s): %v", fa.n, plainText(f.Title), err)
		}
		out[f.Key] = v
	}
	// A field shown only on a condition is left to the agent to check.
	for i, f := range p.Fields {
		if _, ok := out[f.Key]; !ok && f.Required && len(f.When) == 0 {
			return nil, usageError("question %d (%s) needs an answer", i+1, plainText(f.Title))
		}
	}
	return map[string]any{"answer": out}, nil
}

// formNumbers reads option numbers for f; a field without options takes
// the digits as its typed answer.
func formNumbers(f PromptField, a string) (any, error) {
	if len(f.Options) == 0 {
		return formText(f, a)
	}
	var values []string
	for _, s := range strings.Split(a, ",") {
		n, _ := strconv.Atoi(s)
		if n < 1 || n > len(f.Options) {
			return nil, fmt.Errorf("%s is not one of its options (1-%d)", s, len(f.Options))
		}
		values = append(values, f.Options[n-1].Value)
	}
	if f.Type == "multiselect" {
		return values, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("it takes one option")
	}
	return values[0], nil
}

// formText is a typed answer for f, of f's type.
func formText(f PromptField, s string) (any, error) {
	switch f.Type {
	case "number", "integer":
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("it takes a number")
		}
		return n, nil
	case "boolean":
		switch s {
		case "yes", "true":
			return true, nil
		case "no", "false":
			return false, nil
		}
		return nil, fmt.Errorf("it takes yes or no")
	}
	if len(f.Options) > 0 && !f.Custom {
		return nil, fmt.Errorf("it takes one of its options, by number")
	}
	if f.Type == "multiselect" {
		return []string{s}, nil
	}
	return s, nil
}

// printForm prints a form's questions, each with its options numbered.
func (c *cli) printForm(p AgentPrompt) {
	for i, f := range p.Fields {
		fmt.Fprintf(c.out, "Question %d: %s", i+1, plainText(f.Title))
		var notes []string
		switch {
		case f.Type == "multiselect":
			notes = append(notes, "one or more")
		case f.Type == "boolean":
			notes = append(notes, "yes or no")
		case f.Type == "number" || f.Type == "integer":
			notes = append(notes, "a number")
		}
		if !f.Required {
			notes = append(notes, "optional")
		}
		if len(notes) > 0 {
			fmt.Fprintf(c.out, " (%s)", strings.Join(notes, ", "))
		}
		fmt.Fprintln(c.out)
		if f.Description != "" {
			fmt.Fprintf(c.out, "  %s\n", cleanOut(f.Description))
		}
		for j, o := range f.Options {
			fmt.Fprintf(c.out, "  %d. %s", j+1, plainText(o.Label))
			if o.Detail != "" {
				fmt.Fprintf(c.out, " - %s", clipLine(o.Detail, 200))
			}
			fmt.Fprintln(c.out)
		}
		if f.Custom && len(f.Options) > 0 {
			fmt.Fprintf(c.out, "  or a typed answer: --field %d=<answer>\n", i+1)
		}
	}
}

// formAnswerText is a form's answer as a job's history keeps it: each
// option chosen by label, a typed answer only as one (never its text).
func formAnswerText(p AgentPrompt, choice any) string {
	m, _ := choice.(map[string]any)
	answer, _ := m["answer"].(map[string]any)
	var parts []string
	for _, f := range p.Fields {
		v, ok := answer[f.Key]
		if !ok {
			continue
		}
		var values []string
		switch v := v.(type) {
		case string:
			values = []string{v}
		case []string:
			values = v
		default:
			values = []string{""}
		}
		var shown []string
		for _, s := range values {
			label := "a typed answer"
			for _, o := range f.Options {
				if o.Value == s {
					label = o.Label
				}
			}
			shown = append(shown, label)
		}
		parts = append(parts, f.Title+": "+strings.Join(shown, ", "))
	}
	return strings.Join(parts, "; ") + " (" + p.Title + ")"
}
