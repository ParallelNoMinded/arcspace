package c4puml

import (
	"fmt"
	"strings"
)

// Scenario — детерминированный сценарий генерации диаграммы.
// В отличие от LLM-генерации, сценарий гарантирует одинаковый результат
// при одинаковых входных данных (идея из ArchFlow).
type Scenario struct {
	Type        string            `json:"type"`        // sequence, dataflow, er
	Name        string            `json:"name"`        // название сценария
	Description string            `json:"description"` // описание
	Inputs      map[string]string `json:"inputs"`      // входные данные
	Output      string            `json:"output"`      // сгенерированный PlantUML
}

// SequenceScenario — сценарий генерации sequence-диаграммы.
// Генерирует детерминированный sequence на основе участников и сообщений.
type SequenceScenario struct {
	Participants []SequenceParticipant `json:"participants"`
	Messages     []SequenceMessage     `json:"messages"`
	Title        string                `json:"title"`
}

// SequenceParticipant — участник sequence-диаграммы.
type SequenceParticipant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // actor, participant, database, queue
}

// SequenceMessage — сообщение между участниками.
type SequenceMessage struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Text     string `json:"text"`
	Type     string `json:"type"` // sync, async, return
	Protocol string `json:"protocol"` // HTTPS/REST, gRPC, AMQP и т.п.
}

// DataflowScenario — сценарий генерации dataflow-диаграммы.
// Генерирует детерминированный dataflow через границы доверия.
type DataflowScenario struct {
	Entities       []DataflowEntity       `json:"entities"`
	Flows          []DataflowFlow         `json:"flows"`
	TrustBoundaries []TrustBoundary       `json:"trustBoundaries"`
	Title          string                 `json:"title"`
}

// DataflowEntity — сущность на dataflow-диаграмме.
type DataflowEntity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // process, data_store, external_entity
}

// DataflowFlow — поток данных между сущностями.
type DataflowFlow struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label"`
	Protocol string `json:"protocol"`
}

// TrustBoundary — граница доверия.
type TrustBoundary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GenerateSequencePlantUML генерирует детерминированный PlantUML sequence.
// Результат детерминирован: одинаковые входные данные → одинаковый вывод.
func GenerateSequencePlantUML(scenario SequenceScenario) string {
	var b strings.Builder

	b.WriteString("@startuml\n")
	if scenario.Title != "" {
		b.WriteString(fmt.Sprintf("title %s\n", scenario.Title))
	}
	b.WriteString("\n")

	// Участники в порядке объявления
	for _, p := range scenario.Participants {
		switch p.Type {
		case "actor":
			b.WriteString(fmt.Sprintf("actor %s as \"%s\"\n", p.ID, p.Name))
		case "database":
			b.WriteString(fmt.Sprintf("database %s as \"%s\"\n", p.ID, p.Name))
		case "queue":
			b.WriteString(fmt.Sprintf("queue %s as \"%s\"\n", p.ID, p.Name))
		default:
			b.WriteString(fmt.Sprintf("participant %s as \"%s\"\n", p.ID, p.Name))
		}
	}
	b.WriteString("\n")

	// Сообщения
	for _, msg := range scenario.Messages {
		arrow := "->"
		if msg.Type == "async" {
			arrow = "->>"
		} else if msg.Type == "return" {
			arrow = "<--"
		}

		label := msg.Text
		if msg.Protocol != "" {
			label = fmt.Sprintf("%s [%s]", msg.Text, msg.Protocol)
		}

		b.WriteString(fmt.Sprintf("%s %s %s : %s\n", msg.From, arrow, msg.To, label))
	}

	b.WriteString("@enduml\n")
	return b.String()
}

// GenerateDataflowPlantUML генерирует детерминированный PlantUML dataflow.
// Результат детерминирован: одинаковые входные данные → одинаковый вывод.
func GenerateDataflowPlantUML(scenario DataflowScenario) string {
	var b strings.Builder

	b.WriteString("@startuml\n")
	if scenario.Title != "" {
		b.WriteString(fmt.Sprintf("title %s\n", scenario.Title))
	}
	b.WriteString("\n")

	// Границы доверия
	for _, tb := range scenario.TrustBoundaries {
		b.WriteString(fmt.Sprintf("rectangle \"%s\" as %s {\n", tb.Name, tb.ID))
	}

	// Сущности
	for _, e := range scenario.Entities {
		switch e.Type {
		case "process":
			b.WriteString(fmt.Sprintf("circle %s as \"%s\"\n", e.ID, e.Name))
		case "data_store":
			b.WriteString(fmt.Sprintf("database %s as \"%s\"\n", e.ID, e.Name))
		case "external_entity":
			b.WriteString(fmt.Sprintf("rectangle %s as \"%s\"\n", e.ID, e.Name))
		}
	}

	// Закрытие границ доверия (упрощённо: закрываем все)
	for range scenario.TrustBoundaries {
		b.WriteString("}\n")
	}
	b.WriteString("\n")

	// Потоки данных
	for _, flow := range scenario.Flows {
		label := flow.Label
		if flow.Protocol != "" {
			label = fmt.Sprintf("%s [%s]", flow.Label, flow.Protocol)
		}
		b.WriteString(fmt.Sprintf("%s --> %s : %s\n", flow.From, flow.To, label))
	}

	b.WriteString("@enduml\n")
	return b.String()
}

// GenerateERFromColumns генерирует детерминированный ER из списка колонок с _id.
// Идея из ArchFlow: ER-диаграмма строится из колонок, оканчивающихся на _id.
func GenerateERFromColumns(tables []TableColumns) string {
	var b strings.Builder

	b.WriteString("@startuml\n")
	b.WriteString("title Entity Relationship Diagram\n\n")

	// Таблицы
	for _, table := range tables {
		b.WriteString(fmt.Sprintf("class %s {\n", table.Name))
		for _, col := range table.Columns {
			prefix := "+"
			if col.IsPrimaryKey {
				prefix = "#"
			}
			b.WriteString(fmt.Sprintf("  %s %s : %s\n", prefix, col.Name, col.Type))
		}
		b.WriteString("}\n\n")
	}

	// Связи из колонок _id
	for _, table := range tables {
		for _, col := range table.Columns {
			if strings.HasSuffix(col.Name, "_id") && !col.IsPrimaryKey {
				// Извлекаем имя связанной таблицы (убираем _id)
				refTable := strings.TrimSuffix(col.Name, "_id")
				// Ищем таблицу с таким именем (пробуем разные варианты: точное, множественное число)
				found := false
				for _, t := range tables {
					// Точное совпадение
					if strings.EqualFold(t.Name, refTable) {
						b.WriteString(fmt.Sprintf("%s }|--|| %s\n", table.Name, t.Name))
						found = true
						break
					}
					// Множественное число: user -> users, order -> orders
					if strings.EqualFold(t.Name, refTable+"s") || strings.EqualFold(t.Name, refTable+"es") {
						b.WriteString(fmt.Sprintf("%s }|--|| %s\n", table.Name, t.Name))
						found = true
						break
					}
				}
				if !found {
					// Если не нашли — добавляем комментарий
					b.WriteString(fmt.Sprintf("note right of %s : FK %s -> %s (table not found)\n", table.Name, col.Name, refTable))
				}
			}
		}
	}

	b.WriteString("@enduml\n")
	return b.String()
}

// TableColumns — таблица с колонками для ER-диаграммы.
type TableColumns struct {
	Name    string        `json:"name"`
	Columns []ColumnDef   `json:"columns"`
}

// ColumnDef — определение колонки.
type ColumnDef struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	IsPrimaryKey bool   `json:"isPrimaryKey"`
}

// ValidateScenario проверяет корректность сценария.
func ValidateScenario(scenario Scenario) error {
	if scenario.Type == "" {
		return fmt.Errorf("scenario type is required")
	}
	if scenario.Type != "sequence" && scenario.Type != "dataflow" && scenario.Type != "er" {
		return fmt.Errorf("unsupported scenario type: %s", scenario.Type)
	}
	return nil
}