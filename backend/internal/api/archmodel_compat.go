package api

// Совместимость на время выделения модели архитектуры (ADR-057, шаг expand):
// модель и её отрисовка живут в internal/archmodel, разбор PlantUML/OpenAPI —
// в internal/c4puml. Старые имена пакета api ведут туда; шаг migrate заменит
// их прямыми обращениями к модулям, шаг contract удалит этот файл.

import (
	"arcspace/backend/internal/archmodel"
	"arcspace/backend/internal/c4puml"
)

type (
	ArchModel        = archmodel.Model
	ArchNode         = archmodel.Node
	ArchContainer    = archmodel.Container
	ArchRel          = archmodel.Rel
	ArchComponent    = archmodel.Component
	ArchField        = archmodel.Field
	ArchTable        = archmodel.Table
	ArchOperation    = archmodel.Operation
	ArchStep         = archmodel.Step
	ArchScenario     = archmodel.Scenario
	ArchPlatform     = archmodel.Platform
	SchemaProvenance = archmodel.Provenance
	ModelChange      = archmodel.Change
)

const (
	ckService    = archmodel.KindService
	ckUI         = archmodel.KindUI
	ckDB         = archmodel.KindDB
	ckQueue      = archmodel.KindQueue
	ckCache      = archmodel.KindCache
	maxScenarios = archmodel.MaxScenarios
)

var (
	modelTabs           = archmodel.Tabs
	isModelTab          = archmodel.IsTab
	renderAPISpec       = archmodel.RenderAPISpec
	attachPlatform      = archmodel.AttachPlatform
	diffModels          = archmodel.Diff
	mergeModels         = archmodel.Merge
	summarizeChanges    = archmodel.Summarize
	guardBaseline       = archmodel.GuardBaseline
	baselineRegistry    = archmodel.BaselineRegistry
	absorbDiagramEdits  = archmodel.AbsorbDiagramEdits
	dropContainerClones = archmodel.DropContainerClones
	dropComponentsOf    = archmodel.DropComponentsOf
	compNameKey         = archmodel.CompNameKey
	cleanText           = archmodel.CleanText
	inferContainerKind  = archmodel.InferContainerKind
)

// renderModelTab — схема вкладки из модели; nil — вкладка не из модели.
func renderModelTab(m *ArchModel, tab string) *C4Diagram {
	return viewDiagram(archmodel.RenderTab(m, tab))
}

// renderAllModelTabs — все схемы из модели (вкладка → схема).
func renderAllModelTabs(m *ArchModel) map[string]*C4Diagram {
	out := map[string]*C4Diagram{}
	for tab, v := range archmodel.RenderAll(m) {
		out[tab] = viewDiagram(v)
	}
	return out
}

func viewDiagram(v *archmodel.View) *C4Diagram {
	if v == nil {
		return nil
	}
	return &C4Diagram{PumlCode: v.PumlCode, OpenAPISpec: v.OpenAPISpec, Summary: v.Summary, DeployViews: v.DeployViews, Source: diagramSourceModel}
}

// Разбор артефактов (c4puml).
type (
	archElem    = c4puml.Elem
	pumlDiagram = c4puml.Diagram
	seqDiagram  = c4puml.SeqDiagram
	erTable     = c4puml.ERTable
	erDiagram   = c4puml.ERDiagram
	apiEndpoint = c4puml.APIEndpoint
	apiSpec     = c4puml.APISpec
)

const (
	kindActor     = c4puml.KindActor
	kindExternal  = c4puml.KindExternal
	kindSystem    = c4puml.KindSystem
	kindContainer = c4puml.KindContainer
	kindComponent = c4puml.KindComponent
	kindNode      = c4puml.KindNode
	kindBoundary  = c4puml.KindBoundary
)

var (
	canonID          = c4puml.CanonID
	parseC4          = c4puml.ParseC4
	parseSequence    = c4puml.ParseSequence
	parseER          = c4puml.ParseER
	parseOpenAPI     = c4puml.ParseOpenAPI
	erTableKeys      = c4puml.ERTableKeys
	normEndpointPath = c4puml.NormEndpointPath
	identStem        = c4puml.IdentStem
	httpVerbRe       = c4puml.HTTPVerbRe
)
