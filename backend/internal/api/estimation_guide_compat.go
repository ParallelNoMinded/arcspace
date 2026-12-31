package api

import "arcspace/backend/internal/estguide"

// Доменная часть руководства по оценке вынесена в internal/estguide
// (ADR-068, B1 MR-7); здесь — алиасы типов и обёртки для совместимости.

const (
	GuideSectionBenchmarks = estguide.GuideSectionBenchmarks
	GuideSectionLessons    = estguide.GuideSectionLessons

	ProposalAdd    = estguide.ProposalAdd
	ProposalUpdate = estguide.ProposalUpdate
	ProposalRemove = estguide.ProposalRemove

	ProposalPending  = estguide.ProposalPending
	ProposalAccepted = estguide.ProposalAccepted
	ProposalRejected = estguide.ProposalRejected

	maxGuideProposals = estguide.MaxGuideProposals
	maxGuideRuleRunes = estguide.MaxGuideRuleRunes
	guideLockKey      = estguide.GuideLockKey
)

// GuideRule — правило руководства.
type GuideRule = estguide.GuideRule

// EstimationGuide — содержимое версии руководства.
type EstimationGuide = estguide.EstimationGuide

// GuideVersion — версия руководства.
type GuideVersion = estguide.GuideVersion

// GuideProposalArg — предложение Hermes к руководству (MCP).
type GuideProposalArg = estguide.GuideProposalArg

// CalibrationProposal — предложение калибровки и решение по нему.
type CalibrationProposal = estguide.CalibrationProposal

var errRuleGone = estguide.ErrRuleGone

func seedGuide() EstimationGuide { return estguide.SeedGuide() }

func normConfidence(c string) string { return estguide.NormConfidence(c) }

func validateProposals(g EstimationGuide, props []GuideProposalArg) []string {
	return estguide.ValidateProposals(g, props)
}

func applyProposal(g EstimationGuide, p CalibrationProposal, text string) (EstimationGuide, error) {
	return estguide.ApplyProposal(g, p, text)
}

func renderGuideMarkdown(version int, g EstimationGuide) string {
	return estguide.RenderGuideMarkdown(version, g)
}
