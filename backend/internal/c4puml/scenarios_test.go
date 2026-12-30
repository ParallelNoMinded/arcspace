package c4puml

import (
	"strings"
	"testing"
)

func TestGenerateSequencePlantUML(t *testing.T) {
	scenario := SequenceScenario{
		Title: "User Authentication Flow",
		Participants: []SequenceParticipant{
			{ID: "user", Name: "Пользователь", Type: "actor"},
			{ID: "api", Name: "API Gateway", Type: "participant"},
			{ID: "auth", Name: "Auth Service", Type: "participant"},
			{ID: "db", Name: "User DB", Type: "database"},
		},
		Messages: []SequenceMessage{
			{From: "user", To: "api", Text: "Login request", Type: "sync", Protocol: "HTTPS/REST"},
			{From: "api", To: "auth", Text: "Validate credentials", Type: "sync", Protocol: "gRPC"},
			{From: "auth", To: "db", Text: "Query user", Type: "sync", Protocol: "SQL"},
			{From: "db", To: "auth", Text: "User data", Type: "return"},
			{From: "auth", To: "api", Text: "Auth token", Type: "return"},
			{From: "api", To: "user", Text: "Session cookie", Type: "return"},
		},
	}

	result := GenerateSequencePlantUML(scenario)

	if !strings.Contains(result, "@startuml") {
		t.Error("expected @startuml in output")
	}
	if !strings.Contains(result, "@enduml") {
		t.Error("expected @enduml in output")
	}
	if !strings.Contains(result, "actor user") {
		t.Error("expected actor declaration")
	}
	if !strings.Contains(result, "database db") {
		t.Error("expected database declaration")
	}
	if !strings.Contains(result, "HTTPS/REST") {
		t.Error("expected protocol in message")
	}

	t.Logf("Generated sequence:\n%s", result)
}

func TestGenerateDataflowPlantUML(t *testing.T) {
	scenario := DataflowScenario{
		Title: "Data Flow Diagram",
		Entities: []DataflowEntity{
			{ID: "user", Name: "Пользователь", Type: "external_entity"},
			{ID: "api", Name: "API", Type: "process"},
			{ID: "db", Name: "Database", Type: "data_store"},
		},
		Flows: []DataflowFlow{
			{From: "user", To: "api", Label: "Request", Protocol: "HTTPS"},
			{From: "api", To: "db", Label: "Query", Protocol: "SQL"},
		},
		TrustBoundaries: []TrustBoundary{
			{ID: "tb1", Name: "Perimeter"},
		},
	}

	result := GenerateDataflowPlantUML(scenario)

	if !strings.Contains(result, "@startuml") {
		t.Error("expected @startuml in output")
	}
	if !strings.Contains(result, "@enduml") {
		t.Error("expected @enduml in output")
	}
	if !strings.Contains(result, "circle api") {
		t.Error("expected process declaration")
	}
	if !strings.Contains(result, "database db") {
		t.Error("expected data_store declaration")
	}

	t.Logf("Generated dataflow:\n%s", result)
}

func TestGenerateERFromColumns(t *testing.T) {
	tables := []TableColumns{
		{
			Name: "users",
			Columns: []ColumnDef{
				{Name: "id", Type: "UUID", IsPrimaryKey: true},
				{Name: "name", Type: "VARCHAR"},
				{Name: "email", Type: "VARCHAR"},
			},
		},
		{
			Name: "orders",
			Columns: []ColumnDef{
				{Name: "id", Type: "UUID", IsPrimaryKey: true},
				{Name: "user_id", Type: "UUID"},
				{Name: "total", Type: "DECIMAL"},
			},
		},
	}

	result := GenerateERFromColumns(tables)

	if !strings.Contains(result, "@startuml") {
		t.Error("expected @startuml in output")
	}
	if !strings.Contains(result, "class users") {
		t.Error("expected users table")
	}
	if !strings.Contains(result, "class orders") {
		t.Error("expected orders table")
	}
	if !strings.Contains(result, "# id : UUID") {
		t.Error("expected primary key marker")
	}
	// Проверяем связь из orders.user_id на users
	if !strings.Contains(result, "orders }|--|| users") {
		t.Error("expected relationship from orders to users")
	}

	t.Logf("Generated ER:\n%s", result)
}

func TestValidateScenario(t *testing.T) {
	tests := []struct {
		name    string
		scenario Scenario
		valid   bool
	}{
		{
			name: "valid sequence",
			scenario: Scenario{Type: "sequence"},
			valid:  true,
		},
		{
			name: "valid dataflow",
			scenario: Scenario{Type: "dataflow"},
			valid:  true,
		},
		{
			name: "invalid type",
			scenario: Scenario{Type: "invalid"},
			valid:  false,
		},
		{
			name: "empty type",
			scenario: Scenario{Type: ""},
			valid:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateScenario(tt.scenario)
			if (err == nil) != tt.valid {
				t.Errorf("expected valid=%v, got error=%v", tt.valid, err)
			}
		})
	}
}

func TestDeterministicOutput(t *testing.T) {
	// Проверяем, что одинаковые входные данные дают одинаковый вывод
	scenario := SequenceScenario{
		Title: "Test",
		Participants: []SequenceParticipant{
			{ID: "a", Name: "A", Type: "participant"},
			{ID: "b", Name: "B", Type: "participant"},
		},
		Messages: []SequenceMessage{
			{From: "a", To: "b", Text: "Hello", Type: "sync"},
		},
	}

	result1 := GenerateSequencePlantUML(scenario)
	result2 := GenerateSequencePlantUML(scenario)

	if result1 != result2 {
		t.Error("expected deterministic output, but results differ")
	}
}