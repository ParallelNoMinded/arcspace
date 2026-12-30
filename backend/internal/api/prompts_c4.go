package api

import "arcspace/backend/internal/prompts"

// Промпты C4 вынесены в internal/prompts (ADR-068, B1 MR-6); здесь — алиасы
// и обёртки для совместимости вызовов из internal/api.

// PromptType — тип промпта схемы.
type PromptType = prompts.PromptType

const (
	PTC1Context    = prompts.PTC1Context
	PTC2Containers = prompts.PTC2Containers
	PTC3Components = prompts.PTC3Components
	PTDeploy       = prompts.PTDeploy
	PTSequence     = prompts.PTSequence
	PTER           = prompts.PTER
	PTAPIMap       = prompts.PTAPIMap
	PTWbsStories   = prompts.PTWbsStories
	PTTasks        = prompts.PTTasks
	PTOther        = prompts.PTOther
)

// registryHeader — заголовок реестра архитектуры.
const registryHeader = prompts.RegistryHeader

// baseJSONInstruction — инструкция «верни только JSON» с полями.
func baseJSONInstruction(fields ...string) string { return prompts.BaseJSONInstruction(fields...) }

// C4PlantUMLGuide — справочник PlantUML C4-синтаксиса.
const C4PlantUMLGuide = prompts.C4PlantUMLGuide

func C4PromptForType(pt PromptType, requirements, context string) string {
	return prompts.C4PromptForType(pt, requirements, context)
}

func ParsePlantUMLErrorLine(errText string) int { return prompts.ParsePlantUMLErrorLine(errText) }

func ErrorContextLines(code string, lineNo, radius int) string {
	return prompts.ErrorContextLines(code, lineNo, radius)
}

func buildRepairPrompt(typeName, requirements, currentCode, renderError string) string {
	return prompts.BuildRepairPrompt(typeName, requirements, currentCode, renderError)
}

func buildRepairSpecPrompt(currentSpec, validationErrors, feedback string) string {
	return prompts.BuildRepairSpecPrompt(currentSpec, validationErrors, feedback)
}

func pumlEntityNames(code string) map[string]bool { return prompts.PumlEntityNames(code) }

func entityLossRatio(before, after map[string]bool) float64 {
	return prompts.EntityLossRatio(before, after)
}

// Примеры и best practices (обёртки для тестов).
func c1Example() string { return prompts.C1Example() }

func c2Example() string { return prompts.C2Example() }

func c3Example() string { return prompts.C3Example() }

func deployExample() string { return prompts.DeployExample() }

func sequenceExample() string { return prompts.SequenceExample() }

func erExample() string { return prompts.ErExample() }

func apiMapExample() string { return prompts.ApiMapExample() }

