// Package report 将诊断结果与快照渲染为可读报告（Markdown / 结构化），供工程师导出。
package report

import (
	"fmt"
	"strings"

	"task229-causaltrace/internal/model"
)

// Generator 报告生成器。
type Generator struct{}

// NewGenerator 构造报告生成器。
func NewGenerator() *Generator { return &Generator{} }

// RenderMarkdown 将诊断结果渲染为 Markdown 文本。
func (g *Generator) RenderMarkdown(batchID string, r *model.DiagnosisResult, conclusion string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# 因果跨度诊断报告\n\n"))
	b.WriteString(fmt.Sprintf("批次：`%s`\n\n", batchID))
	b.WriteString(fmt.Sprintf("结论：%s\n\n", conclusion))

	b.WriteString(fmt.Sprintf("## 重试环（%d）\n", len(r.RetryLoops)))
	if len(r.RetryLoops) == 0 {
		b.WriteString("_无_\n")
	}
	for i, loop := range r.RetryLoops {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, strings.Join(loop, " → ")))
	}

	b.WriteString(fmt.Sprintf("\n## 缺失边（%d）\n", len(r.MissingEdges)))
	if len(r.MissingEdges) == 0 {
		b.WriteString("_无_\n")
	}
	for i, me := range r.MissingEdges {
		b.WriteString(fmt.Sprintf("%d. `%s` → `%s` [%s] %s\n", i+1, me.ParentSpanID, me.ChildSpanID, me.Kind, me.Note))
	}

	b.WriteString(fmt.Sprintf("\n## 重复消息（%d）\n", len(r.DuplicateMsgs)))
	if len(r.DuplicateMsgs) == 0 {
		b.WriteString("_无_\n")
	}
	for i, mk := range r.DuplicateMsgs {
		b.WriteString(fmt.Sprintf("%d. `%s`\n", i+1, mk))
	}
	return b.String()
}

// RenderSummary 生成单行摘要（用于列表展示）。
func (g *Generator) RenderSummary(r *model.DiagnosisResult) string {
	return fmt.Sprintf("retry_loops=%d missing_edges=%d duplicate_msgs=%d",
		len(r.RetryLoops), len(r.MissingEdges), len(r.DuplicateMsgs))
}
