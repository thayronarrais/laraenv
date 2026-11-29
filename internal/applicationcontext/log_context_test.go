package applicationcontext

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func contextEntry(t *testing.T, payload string) LogEntry {
	t.Helper()
	root := t.TempDir()
	fixtureFile(t, root, "storage/logs/laravel.log", "[2026-11-15 12:00:00] local.ERROR: "+payload+"\n[2026-11-15 12:01:00] local.INFO: Next entry\n")
	logs, err := ReadLogs(context.Background(), root, 20)
	if err != nil || len(logs.Entries) != 2 {
		t.Fatalf("read: %+v %v", logs, err)
	}
	if logs.Entries[1].Message != "Next entry" {
		t.Fatal("context swallowed the following record")
	}
	return logs.Entries[0]
}

func child(t *testing.T, value *LogJSONValue, name string) *LogJSONValue {
	t.Helper()
	if value != nil {
		for i := range value.Children {
			if value.Children[i].Name == name {
				return &value.Children[i]
			}
		}
	}
	t.Fatalf("missing child %q in %+v", name, value)
	return nil
}

func TestLogJSONContextTypesAndExtra(t *testing.T) {
	got := contextEntry(t, `Checkout {order} failed {"order":{"id":9007199254740993,"total":12.50,"active":false,"note":null},"items":["one",2,true],"text":"escaped \"quote\" and {braces}"} {"request_id":"req-123"}`)
	if got.Message != "Checkout {order} failed" || got.Context == nil || got.Context.Kind != "object" {
		t.Fatalf("%+v", got)
	}
	order := child(t, got.Context, "order")
	if id := child(t, order, "id"); id.Kind != "number" || id.Text != "9007199254740993" {
		t.Fatalf("rounded ID: %+v", id)
	}
	if total := child(t, order, "total"); total.Text != "12.50" {
		t.Fatalf("changed number: %+v", total)
	}
	if active := child(t, order, "active"); active.Kind != "boolean" || active.Text != "false" {
		t.Fatalf("%+v", active)
	}
	if note := child(t, order, "note"); note.Kind != "null" {
		t.Fatalf("%+v", note)
	}
	if items := child(t, got.Context, "items"); items.Kind != "array" || len(items.Children) != 3 || items.Children[0].Text != "one" {
		t.Fatalf("%+v", items)
	}
	if child(t, got.Extra, "request_id").Text != "req-123" {
		t.Fatalf("%+v", got.Extra)
	}
}

func TestLogJSONContextMultilineExceptionsAndSeparateStack(t *testing.T) {
	for _, payload := range []string{
		"Failed {\"exception\":\"[object] RuntimeException\n[stacktrace]\n#0 C:/app/Foo.php(9)\n\",\"user\":{\"id\":7}}",
		`Failed {"exception":"[object] RuntimeException\n[stacktrace]\n#0 C:/app/Foo.php(9)\n","user":{"id":7}}`,
		"Failed {\n  \"user\": {\"id\": 7}\n}\n[stacktrace]\n#0 C:/app/Foo.php(9)",
	} {
		got := contextEntry(t, payload)
		if got.Message != "Failed" || child(t, child(t, got.Context, "user"), "id").Text != "7" || !strings.Contains(got.Stack, "#0 C:/app/Foo.php(9)") {
			t.Fatalf("%+v", got)
		}
	}
}

func TestLogJSONContextConservativeFallback(t *testing.T) {
	for _, payload := range []string{
		`Message without context`, `Message {placeholder}`, `Message [not JSON]`,
		`Message {"id":1} is part of the message`, `Message {"id":`,
		`Message {"bad": invalid, "nested": {"id":1}}`,
		`Message {"id":1} {"extra":`,
	} {
		got := contextEntry(t, payload)
		if got.Message != payload || got.Context != nil || got.Extra != nil {
			t.Fatalf("changed ambiguous/invalid payload %q: %+v", payload, got)
		}
	}
	for _, payload := range []string{`Message {}`, `Message []`, `Message [] {"request_id":1}`} {
		got := contextEntry(t, payload)
		if got.Message != "Message" || got.Context == nil {
			t.Fatalf("lost empty context: %+v", got)
		}
	}
}

func TestLogJSONContextRedactsEveryExposedRepresentation(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "storage/logs/laravel.log", "[2026-11-15 12:00:00] local.ERROR: Failed "+`{"user":{"password":"private\"quote","access_token":"private-token"},"secret":{"nested":"private-object"},"cookie":["private-array"],"text":"Bearer private-bearer","api\u005fkey":"private-escaped-key"} {"authorization":"private-extra"}`+"\n")
	got, err := ReadLogs(context.Background(), root, 20)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") {
		t.Fatalf("secret leaked: %s", data)
	}
	if got.Entries[0].Context == nil || child(t, child(t, got.Entries[0].Context, "user"), "password").Text != "[redacted]" {
		t.Fatalf("%+v", got.Entries)
	}
}

func TestLogJSONContextKeepsOutputBounded(t *testing.T) {
	root := t.TempDir()
	var content strings.Builder
	for i := 0; i < 100; i++ {
		content.WriteString("[2026-11-15 12:00:00] local.INFO: Wide {\"items\":[" + strings.Repeat("0,", 150) + "0]}\n")
	}
	fixtureFile(t, root, "storage/logs/laravel.log", content.String())
	got, err := ReadLogs(context.Background(), root, 500)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || len(got.Entries) == 0 || got.Entries[0].Context == nil {
		t.Fatalf("unbounded or missing contexts: %+v", got)
	}
	data, _ := json.Marshal(got.Entries)
	if len(data) > evidenceLimit/2+1024 {
		t.Fatalf("structured entries exceed budget: %d", len(data))
	}
	// Reject excessive nesting without recursively rendering it or losing the text.
	payload := "Deep " + strings.Repeat("[", 40) + "0" + strings.Repeat("]", 40)
	deep := contextEntry(t, payload)
	if deep.Context != nil || deep.Message != payload {
		t.Fatalf("deep context: %+v", deep)
	}
}

func TestLogJSONContextIncompleteRecordAndContinuationLimits(t *testing.T) {
	root := t.TempDir()
	for _, payload := range []string{
		`Oversized {"value":"` + strings.Repeat("x", logRecordLimit) + `"}`,
		"Broken context {\"user\": {\"id\": 7}\n[stacktrace]\n#0 example.php:10",
		"Plain exception\n" + strings.Repeat("#0 example.php:10 "+strings.Repeat("x", 128)+"\n", 65),
	} {
		fixtureFile(t, root, "storage/logs/laravel.log", "[2026-11-15 12:00:00] local.ERROR: "+payload+"\n[2026-11-15 12:01:00] local.INFO: Next entry\n")
		got, err := ReadLogs(context.Background(), root, 500)
		if err != nil || len(got.Entries) != 2 {
			t.Fatalf("%+v %v", got, err)
		}
		if got.Entries[0].Context != nil || got.Entries[1].Message != "Next entry" {
			t.Fatalf("misparsed incomplete record: %+v", got.Entries)
		}
		if len(payload) > 8192 && !got.Truncated {
			t.Fatal("missing truncation notice")
		}
	}
}
