package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/rules"
)

// One account without a connection must not stop the other one, and the user must see which one failed.
func TestOneAccountIsBroken(t *testing.T) {
	for name, act := range map[string]func(*env) (*core.Result, error){
		"scan": func(env *env) (*core.Result, error) { return env.a.Scan() },
		"archive": func(env *env) (*core.Result, error) {
			return env.result(Step{Do: "archive", IDs: env.ids(groups.Patterned)})
		},
		"decide": func(env *env) (*core.Result, error) {
			_, row := env.row(groups.Patterned)
			return env.result(Step{Do: "decide", Key: row.Key, Action: "once", Seen: 99})
		},
		"rule": func(env *env) (*core.Result, error) {
			_, row := env.row(groups.Patterned)
			return env.result(Step{Do: "rule", Rule: rules.Timed{Sender: row.Sender, Pattern: row.Pattern}})
		},
		"edit": func(env *env) (*core.Result, error) {
			_, row := env.row(groups.Patterned)
			return env.a.EditRule(rules.RuleEdit{Sender: row.Sender, Pattern: row.Pattern, Action: "spam"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := setup(t, imap.CapMove, imap.CapUIDPlus)
			env.send("work", bot, "Report number %d is ready", 4)
			env.send("private", bot, "Report number %d is ready", 4)
			env.scan()
			env.a.HangUp()
			env.a.Secrets = onlyWork{}
			result, err := act(env)
			if err != nil {
				t.Fatal(err)
			}
			if text := strings.Join(result.Errors, "\n"); !strings.Contains(text, "private: ") || strings.Contains(text, "work: ") {
				t.Error("errors:", result.Errors)
			}
			if name != "scan" {
				env.count("work", "INBOX", 0)
			}
			env.count("private", "INBOX", 4)
			env.a.Secrets = secrets{}
			env.scan()
		})
	}
}

// onlyWork has lost the password of the other account.
type onlyWork struct{ secrets }

func (onlyWork) Get(key string) (string, error) {
	if strings.Contains(key, "private") {
		return "", errors.New("no password")
	}
	return demo.Password, nil
}

// result runs one step and leaves the errors in the result.
func (e *env) result(step Step) (*core.Result, error) {
	results, err := e.a.Batch([]Step{step})
	if err != nil {
		return nil, err
	}
	return results[0], nil
}
